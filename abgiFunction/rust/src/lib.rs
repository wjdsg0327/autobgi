use std::ffi::{CStr, CString, OsStr};
use std::os::raw::c_char;
use std::os::windows::ffi::OsStrExt;
use std::path::Path;
use std::thread;
use std::time::Duration;
use uiautomation::controls::ControlType;
use uiautomation::patterns::UIInvokePattern;
use uiautomation::{UIAutomation, UIElement};

#[link(name = "shell32")]
extern "system" {
    fn ShellExecuteW(
        hwnd: isize,
        lp_operation: *const u16,
        lp_file: *const u16,
        lp_parameters: *const u16,
        lp_directory: *const u16,
        n_show_cmd: i32,
    ) -> isize;
}

#[link(name = "user32")]
extern "system" {
    fn ShowWindow(hwnd: isize, n_cmd_show: i32) -> i32;
    fn IsIconic(hwnd: isize) -> i32;
    fn SetForegroundWindow(hwnd: isize) -> i32;
    fn BringWindowToTop(hwnd: isize) -> i32;
    fn SetWindowPos(
        hwnd: isize,
        hwnd_insert_after: isize,
        x: i32,
        y: i32,
        cx: i32,
        cy: i32,
        u_flags: u32,
    ) -> i32;
    fn SwitchToThisWindow(hwnd: isize, f_alt_tab: i32);
    fn keybd_event(b_vk: u8, b_scan: u8, dw_flags: u32, dw_extra_info: usize);
}

fn to_wide(s: &OsStr) -> Vec<u16> {
    s.encode_wide().chain(std::iter::once(0)).collect()
}

/// 强行将窗口提到最前并获取焦点（专治无窗口后台进程被 Windows 前台锁拦截）
fn force_focus_window(window: &UIElement) {
    const HWND_TOPMOST: isize = -1;
    const HWND_NOTOPMOST: isize = -2;
    const SWP_NOSIZE: u32 = 0x0001;
    const SWP_NOMOVE: u32 = 0x0002;
    const SWP_SHOWWINDOW: u32 = 0x0040;
    const VK_MENU: u8 = 0x12; // Alt 键
    const KEYEVENTF_EXTENDEDKEY: u32 = 0x0001;
    const KEYEVENTF_KEYUP: u32 = 0x0002;

    if let Ok(handle) = window.get_native_window_handle() {
        let hwnd: isize = handle.into();
        if hwnd != 0 {
            unsafe {
                // 1. 恢复最小化或确保显示
                if IsIconic(hwnd) != 0 {
                    ShowWindow(hwnd, 9); // SW_RESTORE
                } else {
                    ShowWindow(hwnd, 5); // SW_SHOW
                }

                // 2. TopMost 闪烁：强行把窗口拉到所有普通窗口最顶层，防止被遮挡
                let flags = SWP_NOMOVE | SWP_NOSIZE | SWP_SHOWWINDOW;
                SetWindowPos(hwnd, HWND_TOPMOST, 0, 0, 0, 0, flags);
                SetWindowPos(hwnd, HWND_NOTOPMOST, 0, 0, 0, 0, flags);

                // 3. 模拟 Alt 键绕过 Windows 前台锁，强制切换输入焦点
                keybd_event(VK_MENU, 0, KEYEVENTF_EXTENDEDKEY, 0);
                BringWindowToTop(hwnd);
                SetForegroundWindow(hwnd);
                SwitchToThisWindow(hwnd, 1);
                keybd_event(VK_MENU, 0, KEYEVENTF_EXTENDEDKEY | KEYEVENTF_KEYUP, 0);
            }
        }
    }
    let _ = window.set_focus();
}

fn run_bgi_task(bgi_path: &str) -> Result<(), String> {
    let path = Path::new(bgi_path);
    if !path.exists() {
        return Err(format!("找不到文件: {}", bgi_path));
    }

    // 1. 通过 ShellExecuteW 启动 BGI（彻底断绝父进程控制台/管道句柄继承）
    let verb = to_wide(OsStr::new("open"));
    let file = to_wide(path.as_os_str());
    let dir = path.parent().map(|p| to_wide(p.as_os_str()));
    let dir_ptr = dir.as_ref().map_or(std::ptr::null(), |v| v.as_ptr());

    let ret = unsafe {
        ShellExecuteW(
            0,
            verb.as_ptr(),
            file.as_ptr(),
            std::ptr::null(),
            dir_ptr,
            1, // SW_SHOWNORMAL
        )
    };
    if ret <= 32 {
        return Err(format!("ShellExecuteW 启动 BGI 失败，错误码: {}", ret));
    }

    // 2. 初始化 UI Automation
    let automation = UIAutomation::new().map_err(|e| format!("初始化 UIA 失败: {}", e))?;

    // 3. 等待 BGI 主窗口出现并强制置顶聚焦
    let main_window = automation
        .create_matcher()
        .control_type(ControlType::Window)
        .contains_name("更好的原神")
        .timeout(15000)
        .find_first()
        .map_err(|e| format!("等待 BGI 主窗口超时: {}", e))?;

    force_focus_window(&main_window);
    thread::sleep(Duration::from_millis(500));

    // 4. 在主窗口内查找最靠右的「打开」控件并点击
    let open_elements = automation
        .create_matcher()
        .from(main_window)
        .depth(25)
        .name("打开")
        .timeout(10000)
        .find_all()
        .map_err(|e| format!("未找到「打开」控件: {}", e))?;

    let open_target = open_elements
        .iter()
        .filter_map(|el| {
            let r = el.get_bounding_rectangle().ok()?;
            let width = r.get_right() - r.get_left();
            if width > 0 {
                Some((r.get_left(), el))
            } else {
                None
            }
        })
        .max_by_key(|(left, _)| *left)
        .map(|(_, el)| el)
        .ok_or_else(|| "匹配到的「打开」控件不可见或坐标无效".to_string())?;

    open_target
        .click()
        .map_err(|e| format!("点击「打开」失败: {}", e))?;

    // 5. 等待「BetterGI 桌面分身」窗口完全弹出并强制置顶聚焦
    thread::sleep(Duration::from_millis(1000));

    let clone_window = automation
        .create_matcher()
        .control_type(ControlType::Window)
        .contains_name("桌面分身")
        .timeout(10000)
        .find_first()
        .map_err(|e| format!("等待「桌面分身」窗口超时: {}", e))?;

    force_focus_window(&clone_window);
    thread::sleep(Duration::from_millis(800));

    // 6. 查找「启动并连接」控件（兼容图标/空格，同时排除上方提示段落）
    let connect_elements = automation
        .create_matcher()
        .from(clone_window)
        .depth(25)
        .contains_name("启动并连接")
        .timeout(10000)
        .find_all()
        .map_err(|e| format!("未找到「启动并连接」控件: {}", e))?;

    let mut connect_target = None;
    for el in &connect_elements {
        let name = el.get_name().unwrap_or_default();
        let ctype = el.get_control_type().ok();
        let rect = el.get_bounding_rectangle().ok();

        // 排除上方提示文字
        if name.contains("RDP") || name.contains("独立桌面") {
            continue;
        }

        if let Some(r) = rect {
            if (r.get_right() - r.get_left()) > 0 && (r.get_bottom() - r.get_top()) > 0 {
                connect_target = Some(el.clone());
                if ctype == Some(ControlType::Button) {
                    break;
                }
            }
        }
    }

    let target =
        connect_target.ok_or_else(|| "未找到可见的「启动并连接」按钮".to_string())?;

    // 7. 优先通过 Invoke 触发（自身或父级按钮），失败则回退到物理鼠标点击
    let mut invoked = false;
    if let Ok(invoke) = target.get_pattern::<UIInvokePattern>() {
        if invoke.invoke().is_ok() {
            invoked = true;
        }
    } else if let Ok(walker) = automation.get_control_view_walker() {
        if let Ok(parent) = walker.get_parent(&target) {
            if let Ok(invoke) = parent.get_pattern::<UIInvokePattern>() {
                if invoke.invoke().is_ok() {
                    invoked = true;
                }
            }
        }
    }

    if !invoked {
        target
            .click()
            .map_err(|e| format!("点击「启动并连接」失败: {}", e))?;
    }

    Ok(())
}

/// 导出给 Go 调用的函数
/// 返回 NULL (0) 表示成功；返回非空指针表示错误信息（需调用 free_string 释放）
#[no_mangle]
pub extern "C" fn start_bgi_and_click_clone(bgi_path: *const c_char) -> *mut c_char {
    if bgi_path.is_null() {
        return to_c_error("传入的 bgi_path 为空");
    }

    let path_str = match unsafe { CStr::from_ptr(bgi_path) }.to_str() {
        Ok(s) => s,
        Err(_) => return to_c_error("bgi_path 不是有效的 UTF-8 字符串"),
    };

    match run_bgi_task(path_str) {
        Ok(_) => std::ptr::null_mut(),
        Err(err_msg) => to_c_error(&err_msg),
    }
}

/// 释放错误信息字符串内存
#[no_mangle]
pub extern "C" fn free_string(ptr: *mut c_char) {
    if !ptr.is_null() {
        unsafe {
            let _ = CString::from_raw(ptr);
        }
    }
}

fn to_c_error(msg: &str) -> *mut c_char {
    CString::new(msg)
        .map(|s| s.into_raw())
        .unwrap_or(std::ptr::null_mut())
}