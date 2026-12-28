// 将进程匹配和连接核验拆开，导出层只有在真实连接证据成立后才返回成功。
mod connection;
mod matching;

use std::ffi::{CStr, CString};
use std::os::raw::c_char;
use std::path::Path;
use std::thread;
use std::time::Duration;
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

/// 强行将指定句柄窗口提到最前并获取焦点（专治无窗口后台进程被 Windows 前台锁拦截）
fn force_focus_hwnd(hwnd: isize) {
    const HWND_TOPMOST: isize = -1;
    const HWND_NOTOPMOST: isize = -2;
    const SWP_NOSIZE: u32 = 0x0001;
    const SWP_NOMOVE: u32 = 0x0002;
    const SWP_SHOWWINDOW: u32 = 0x0040;
    const VK_MENU: u8 = 0x12; // Alt 键
    const KEYEVENTF_EXTENDEDKEY: u32 = 0x0001;
    const KEYEVENTF_KEYUP: u32 = 0x0002;

    if hwnd == 0 {
        return;
    }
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

/// 强行将 UIA 窗口提到最前并获取焦点
fn force_focus_window(window: &UIElement) {
    if let Ok(handle) = window.get_native_window_handle() {
        force_focus_hwnd(handle.into());
    }
    let _ = window.set_focus();
}

// 复用已定位的桌面分身控制窗执行连接确认或点击「启动并连接」。
fn connect_clone_window(automation: &UIAutomation, clone_window: &UIElement) -> Result<(), String> {
    let mut monitor = connection::ConnectionMonitor::capture_before(clone_window)?;
    if monitor.is_confirmed_connected(automation, clone_window)? {
        return Ok(());
    }

    // 优先稳定的 StartButton 标识，兼容旧版精确动作文本；若未找到按钮再复核一次连接态。
    let target = match matching::find_connect_button(automation, clone_window) {
        Ok(button) => button,
        Err(error) => {
            if monitor.is_confirmed_connected(automation, clone_window)? {
                return Ok(());
            }
            return Err(error);
        }
    };

    matching::activate_element(&target, false, "启动并连接")?;

    // 按钮命令已发出还不算连接成功；活动子会话和目标 RDP 窗口均需通过验证。
    monitor.wait_for_connection(automation, clone_window)
}

// 处理已存在的桌面分身控制窗句柄：已连接则零 UIA 直接返回，否则聚焦后继续连接。
fn handle_existing_clone_hwnd(
    clone_hwnd: isize,
    process_id: u32,
    session_id: u32,
    automation: Option<&UIAutomation>,
) -> Result<(), String> {
    if connection::is_hwnd_connected_fast(clone_hwnd, process_id, session_id)? {
        return Ok(());
    }
    force_focus_hwnd(clone_hwnd);
    thread::sleep(Duration::from_millis(400));
    let owned_automation;
    let uia = match automation {
        Some(existing) => existing,
        None => {
            owned_automation = UIAutomation::new().map_err(|e| format!("初始化 UIA 失败: {}", e))?;
            &owned_automation
        }
    };
    let clone_window = uia
        .element_from_handle(clone_hwnd.into())
        .map_err(|e| format!("封装桌面分身控制窗失败: {}", e))?;
    connect_clone_window(uia, &clone_window)
}

fn run_bgi_task(bgi_path: &str) -> Result<(), String> {
    let path = Path::new(bgi_path);
    if !path.is_file() {
        return Err(format!("找不到 BetterGI 可执行文件: {}", bgi_path));
    }
    let expected_path = path
        .canonicalize()
        .map_err(|error| format!("规范化 BetterGI 路径失败: {}", error))?;
    let session_id = matching::current_session_id()?;

    // 1. 快路径：目标进程与桌面分身控制窗已存在时跳过主窗口和首页查找。
    if let Some(pid) = matching::find_existing_bgi_process(&expected_path, session_id)? {
        if let Some(clone_hwnd) = matching::find_clone_window_hwnd(pid)? {
            return handle_existing_clone_hwnd(clone_hwnd, pid, session_id, None);
        }
    }

    // 2. 常规路径：启动/唤醒 BetterGI 并校验唯一主窗口。
    let launch = matching::start_bgi(path)?;
    let automation = UIAutomation::new().map_err(|e| format!("初始化 UIA 失败: {}", e))?;
    let main_window = matching::find_main_window(&automation, &launch)?;
    let process_id = main_window
        .get_process_id()
        .map_err(|error| format!("读取 BetterGI 主窗进程失败: {}", error))?;

    // 唤醒主程序后若分身控制窗已出现，直接切入快路径。
    if let Some(clone_hwnd) = matching::find_clone_window_hwnd(process_id)? {
        return handle_existing_clone_hwnd(clone_hwnd, process_id, session_id, Some(&automation));
    }

    force_focus_window(&main_window);
    thread::sleep(Duration::from_millis(300));

    // 3. 当前页未见分身卡片时自动通过左侧导航栏切回启动页/首页，并支持滚动可见。
    let open_target = matching::find_or_navigate_open_button(&automation, &main_window)?;
    matching::activate_element(&open_target, false, "打开")?;

    // 4. 用纯 Win32 等待桌面分身控制窗出现，聚焦后执行状态核验与连接。
    let clone_hwnd = matching::wait_for_clone_window_hwnd(process_id, Duration::from_secs(10))?;
    force_focus_hwnd(clone_hwnd);
    thread::sleep(Duration::from_millis(500));
    let clone_window = automation
        .element_from_handle(clone_hwnd.into())
        .map_err(|e| format!("封装桌面分身控制窗失败: {}", e))?;
    connect_clone_window(&automation, &clone_window)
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
