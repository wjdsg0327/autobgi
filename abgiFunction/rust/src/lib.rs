// 将进程匹配和连接核验拆开，导出层只有在真实连接证据成立后才返回成功。
mod connection;
mod matching;

use std::ffi::{CStr, CString};
use std::os::raw::c_char;
use std::path::Path;
use std::thread;
use std::time::Duration;
use uiautomation::patterns::UIInvokePattern;
use uiautomation::{UIAutomation, UIElement};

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

    // 1. 保留 Shell 启动方式并保存启动 PID，单实例接管只允许唯一同路径、同会话进程。
    let launch = matching::start_bgi(path)?;

    // 2. 初始化 UI Automation
    let automation = UIAutomation::new().map_err(|e| format!("初始化 UIA 失败: {}", e))?;

    // 3. 主窗口必须属于校验过的目标进程，拒绝仅凭相同标题选择其他 BetterGI。
    let main_window = matching::find_main_window(&automation, &launch)?;
    let process_id = main_window
        .get_process_id()
        .map_err(|error| format!("读取 BetterGI 主窗进程失败: {}", error))?;

    force_focus_window(&main_window);
    thread::sleep(Duration::from_millis(500));

    // 4. 只允许桌面分身卡片内唯一的打开按钮，避免全页面坐标排序造成误点击。
    let open_target = matching::find_open_button(&automation, &main_window)?;

    open_target
        .click()
        .map_err(|e| format!("点击「打开」失败: {}", e))?;

    // 5. 等待「BetterGI 桌面分身」窗口完全弹出并强制置顶聚焦
    thread::sleep(Duration::from_millis(1000));

    // 桌面分身控制窗必须属于刚确认的主窗进程，标题相似的其他会话窗口不参与匹配。
    let clone_window = matching::find_clone_window(&automation, process_id)?;

    force_focus_window(&clone_window);
    thread::sleep(Duration::from_millis(800));

    // 6. 点击前记录子会话基线，已有明确连接证据时直接返回，避免重复启动。
    let mut monitor = connection::ConnectionMonitor::capture_before(&clone_window)?;
    if monitor.is_confirmed_connected(&automation, &clone_window)? {
        return Ok(());
    }

    // 优先稳定的 StartButton 标识，兼容旧版精确动作文本，但不执行提示段落。
    let target = matching::find_connect_button(&automation, &clone_window)?;

    // 7. 只执行已校验的目标按钮，不再向未知父级控件转发调用。
    let mut invoked = false;
    if let Ok(invoke) = target.get_pattern::<UIInvokePattern>() {
        if invoke.invoke().is_ok() {
            invoked = true;
        }
    }

    if !invoked {
        target
            .click()
            .map_err(|e| format!("点击「启动并连接」失败: {}", e))?;
    }

    // 8. 按钮命令已发出还不算连接成功；活动子会话和目标 RDP 窗口均需通过验证。
    monitor.wait_for_connection(&automation, &clone_window)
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
