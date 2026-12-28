use std::ffi::{c_void, OsStr};
use std::os::windows::ffi::OsStrExt;
use std::path::{Path, PathBuf};
use std::thread;
use std::time::{Duration, Instant};
use uiautomation::controls::ControlType;
use uiautomation::core::UIMatcherMode;
use uiautomation::patterns::{UIInvokePattern, UIScrollItemPattern, UISelectionItemPattern};
use uiautomation::{UIAutomation, UIElement};

// 保留 ShellExecute 的启动方式，同时请求进程句柄，避免按标题操作其他 BetterGI 实例。
#[repr(C)]
struct ShellExecuteInfo {
    size: u32,
    mask: u32,
    window: isize,
    verb: *const u16,
    file: *const u16,
    parameters: *const u16,
    directory: *const u16,
    show: i32,
    instance: isize,
    item_list: *mut c_void,
    class: *const u16,
    class_key: isize,
    hot_key: u32,
    icon: isize,
    process: isize,
}

// Win32 调用仅用于启动和核对进程身份，不终止任何已有 BetterGI 进程。
#[link(name = "shell32")]
extern "system" {
    fn ShellExecuteExW(info: *mut ShellExecuteInfo) -> i32;
}

// 进程路径和 Windows 会话共同限定单实例接管，跨会话或不同安装目录一律不匹配。
#[link(name = "kernel32")]
extern "system" {
    fn CloseHandle(handle: isize) -> i32;
    fn OpenProcess(access: u32, inherit: i32, process_id: u32) -> isize;
    fn GetProcessId(handle: isize) -> u32;
    fn GetCurrentProcessId() -> u32;
    fn ProcessIdToSessionId(process_id: u32, session_id: *mut u32) -> i32;
    fn QueryFullProcessImageNameW(
        process: isize,
        flags: u32,
        name: *mut u16,
        length: *mut u32,
    ) -> i32;
    fn WaitForSingleObject(handle: isize, milliseconds: u32) -> u32;
    fn K32EnumProcesses(process_ids: *mut u32, buffer_size: u32, returned: *mut u32) -> i32;
}

// 顶层分身控制窗定位仅依赖纯 Win32，避免 UIA 全树遍历撞上 RDP ActiveX 控件。
#[link(name = "user32")]
extern "system" {
    fn EnumWindows(
        callback: unsafe extern "system" fn(isize, isize) -> i32,
        parameter: isize,
    ) -> i32;
    fn GetWindowTextW(window: isize, text: *mut u16, maximum_count: i32) -> i32;
    fn GetWindowThreadProcessId(window: isize, process_id: *mut u32) -> u32;
    fn IsWindow(window: isize) -> i32;
    fn IsWindowVisible(window: isize) -> i32;
}

// 所有进程句柄在离开作用域时关闭，UIA 失败和超时路径也不会泄漏句柄。
struct ProcessHandle(isize);

impl Drop for ProcessHandle {
    fn drop(&mut self) {
        unsafe {
            CloseHandle(self.0);
        }
    }
}

// 启动结果保存进程身份；单实例接管仅在启动进程已经退出或未提供句柄时启用。
pub struct BgiLaunch {
    process: Option<ProcessHandle>,
    expected_path: PathBuf,
    session_id: u32,
}

// 参数和路径都用 UTF-16 传给 Win32，不受中文安装目录影响。
fn to_wide(value: &OsStr) -> Vec<u16> {
    value.encode_wide().chain(std::iter::once(0)).collect()
}

// 去掉扩展路径前缀并统一大小写，只用于比较已规范化的完整可执行文件路径。
fn path_identity(path: &Path) -> Option<String> {
    let canonical = path.canonicalize().ok()?;
    let text = canonical.to_str()?;
    Some(text.strip_prefix(r"\\?\").unwrap_or(text).to_lowercase())
}

// 标题、按钮文字中的空白和图标不参与匹配，同时兼容已确认的中英文案。
fn normalized_name(name: &str) -> String {
    name.chars()
        .filter(|character| character.is_alphanumeric())
        .flat_map(char::to_lowercase)
        .collect()
}

// 物理点击前必须具备有效矩形并且不在屏幕外，防止点击隐藏节点的旧坐标。
fn is_visible(element: &UIElement) -> bool {
    !element.is_offscreen().unwrap_or(true)
        && element
            .get_bounding_rectangle()
            .map(|rect| rect.get_width() > 0 && rect.get_height() > 0)
            .unwrap_or(false)
}

// 按钮只能在启用、可见且属于当前 BetterGI 进程时被执行。
fn is_action_button(element: &UIElement, process_id: u32) -> bool {
    element.get_control_type().ok() == Some(ControlType::Button)
        && element.get_process_id().ok() == Some(process_id)
        && element.is_enabled().unwrap_or(false)
        && is_visible(element)
}

// 先校验实际文件并使用完整路径启动，返回值携带启动 PID 所需的句柄。
pub fn start_bgi(path: &Path) -> Result<BgiLaunch, String> {
    if !path.is_file() {
        return Err(format!("BetterGI 路径不是可执行文件: {}", path.display()));
    }
    let expected_path = path
        .canonicalize()
        .map_err(|error| format!("规范化 BetterGI 路径失败: {}", error))?;
    let executable = if path.is_absolute() {
        path.to_path_buf()
    } else {
        std::env::current_dir()
            .map_err(|error| format!("获取当前目录失败: {}", error))?
            .join(path)
    };
    let verb = to_wide(OsStr::new("open"));
    let file = to_wide(executable.as_os_str());
    let directory = executable
        .parent()
        .map(|parent| to_wide(parent.as_os_str()));
    let mut info = ShellExecuteInfo {
        size: std::mem::size_of::<ShellExecuteInfo>() as u32,
        mask: 0x00000040 | 0x00000100 | 0x00000400,
        window: 0,
        verb: verb.as_ptr(),
        file: file.as_ptr(),
        parameters: std::ptr::null(),
        directory: directory
            .as_ref()
            .map_or(std::ptr::null(), |value| value.as_ptr()),
        show: 1,
        instance: 0,
        item_list: std::ptr::null_mut(),
        class: std::ptr::null(),
        class_key: 0,
        hot_key: 0,
        icon: 0,
        process: 0,
    };
    if unsafe { ShellExecuteExW(&mut info) } == 0 {
        return Err(format!(
            "ShellExecuteExW 启动 BGI 失败: {}",
            std::io::Error::last_os_error()
        ));
    }
    let process = (info.process != 0).then(|| ProcessHandle(info.process));
    let mut session_id = 0;
    if unsafe { ProcessIdToSessionId(GetCurrentProcessId(), &mut session_id) } == 0 {
        return Err(format!(
            "读取当前 Windows 会话失败: {}",
            std::io::Error::last_os_error()
        ));
    }
    Ok(BgiLaunch {
        process,
        expected_path,
        session_id,
    })
}

// 不信任同名进程：打开进程后读取系统报告的完整镜像路径和会话号。
fn process_matches(process_id: u32, expected_path: &Path, session_id: u32) -> bool {
    let mut actual_session = 0;
    if unsafe { ProcessIdToSessionId(process_id, &mut actual_session) } == 0
        || actual_session != session_id
    {
        return false;
    }
    let handle = unsafe { OpenProcess(0x1000, 0, process_id) };
    if handle == 0 {
        return false;
    }
    let process = ProcessHandle(handle);
    let mut buffer = vec![0u16; 32768];
    let mut length = buffer.len() as u32;
    if unsafe { QueryFullProcessImageNameW(process.0, 0, buffer.as_mut_ptr(), &mut length) } == 0 {
        return false;
    }
    let actual = PathBuf::from(String::from_utf16_lossy(&buffer[..length as usize]));
    matches!((path_identity(&actual), path_identity(expected_path)), (Some(actual), Some(expected)) if actual == expected)
}

// 读取当前进程所在的 Windows 会话 ID。
pub fn current_session_id() -> Result<u32, String> {
    let mut session_id = 0;
    if unsafe { ProcessIdToSessionId(GetCurrentProcessId(), &mut session_id) } == 0 {
        return Err(format!(
            "读取当前 Windows 会话失败: {}",
            std::io::Error::last_os_error()
        ));
    }
    Ok(session_id)
}

// 枚举当前会话中匹配完整路径的唯一 BetterGI 进程，多个候选时拒绝猜测。
pub fn find_existing_bgi_process(expected_path: &Path, session_id: u32) -> Result<Option<u32>, String> {
    let mut process_ids = vec![0u32; 1024];
    let returned = loop {
        let mut returned = 0;
        let buffer_size = (process_ids.len() * std::mem::size_of::<u32>()) as u32;
        if unsafe { K32EnumProcesses(process_ids.as_mut_ptr(), buffer_size, &mut returned) } == 0 {
            return Err(format!(
                "枚举 BetterGI 进程失败: {}",
                std::io::Error::last_os_error()
            ));
        }
        if returned < buffer_size {
            break returned as usize / std::mem::size_of::<u32>();
        }
        process_ids.resize(process_ids.len() * 2, 0);
    };
    let matches: Vec<u32> = process_ids[..returned]
        .iter()
        .copied()
        .filter(|process_id| process_matches(*process_id, expected_path, session_id))
        .collect();
    match matches.as_slice() {
        [] => Ok(None),
        [process_id] => Ok(Some(*process_id)),
        _ => Err(format!(
            "单实例接管发现多个同路径 BetterGI 进程 {:?}，无法安全确定目标",
            matches
        )),
    }
}

// 单实例接管不猜测目标：仅允许当前 Windows 会话中唯一的同路径进程。
fn matching_process_id(launch: &BgiLaunch) -> Result<Option<u32>, String> {
    if let Some(process) = &launch.process {
        match unsafe { WaitForSingleObject(process.0, 0) } {
            258 => {
                let process_id = unsafe { GetProcessId(process.0) };
                return if process_id != 0
                    && process_matches(process_id, &launch.expected_path, launch.session_id)
                {
                    Ok(Some(process_id))
                } else {
                    Err("启动进程的路径或 Windows 会话身份校验失败，已停止窗口操作".to_string())
                };
            }
            0 => {}
            _ => return Err("无法确认启动进程状态，已停止窗口操作".to_string()),
        }
    }
    find_existing_bgi_process(&launch.expected_path, launch.session_id)
}

// 桌面分身控制窗与分身中的 BetterGI 主窗标题不同，禁止把会话内主窗当作控制窗。
fn is_clone_title(name: &str) -> bool {
    matches!(
        normalized_name(name).as_str(),
        "bettergi桌面分身" | "桌面分身" | "bettergivirtualdesktop" | "bettergichildsession"
    )
}

// 首页/启动导航项名称只做精确归一化匹配，避免误命中其他模块或说明文本。
fn is_home_nav_name(name: &str) -> bool {
    matches!(
        normalized_name(name).as_str(),
        "启动" | "首页" | "start" | "home"
    )
}

// 限定左侧导航条几何范围，防止误点主内容区的“启动”按钮。
fn is_in_left_nav_strip(win_left: i32, win_right: i32, item_left: i32, item_right: i32) -> bool {
    let win_width = win_right - win_left;
    if win_width <= 0 || item_right <= item_left {
        return false;
    }
    let max_right = win_left + ((win_width * 2) / 5).min(360);
    item_left >= win_left - 8 && item_left <= win_left + 100 && item_right <= max_right
}

// 使用纯 Win32 EnumWindows 定位目标进程已打开的桌面分身控制窗（最小化窗仍可见）。
pub fn find_clone_window_hwnd(process_id: u32) -> Result<Option<isize>, String> {
    struct SearchContext {
        process_id: u32,
        matches: Vec<isize>,
    }

    unsafe extern "system" fn inspect_window(window: isize, parameter: isize) -> i32 {
        let context = &mut *(parameter as *mut SearchContext);
        if IsWindow(window) == 0 || IsWindowVisible(window) == 0 {
            return 1;
        }
        let mut owner_pid = 0;
        if GetWindowThreadProcessId(window, &mut owner_pid) == 0 || owner_pid != context.process_id
        {
            return 1;
        }
        let mut text = [0u16; 256];
        let length = GetWindowTextW(window, text.as_mut_ptr(), text.len() as i32);
        if length > 0 && is_clone_title(&String::from_utf16_lossy(&text[..length as usize])) {
            context.matches.push(window);
        }
        1
    }

    let mut context = SearchContext {
        process_id,
        matches: Vec::new(),
    };
    unsafe {
        EnumWindows(
            inspect_window,
            (&mut context as *mut SearchContext) as isize,
        );
    }
    match context.matches.as_slice() {
        [] => Ok(None),
        [hwnd] => Ok(Some(*hwnd)),
        _ => Err("同一 BetterGI 进程匹配到多个桌面分身控制窗，已停止操作".to_string()),
    }
}

// 以纯 Win32 短轮询等待目标进程的桌面分身控制窗出现。
pub fn wait_for_clone_window_hwnd(process_id: u32, timeout: Duration) -> Result<isize, String> {
    let started = Instant::now();
    loop {
        if let Some(hwnd) = find_clone_window_hwnd(process_id)? {
            return Ok(hwnd);
        }
        if started.elapsed() >= timeout {
            return Err(format!(
                "等待同一 BetterGI 进程的桌面分身控制窗超时（{} 秒）",
                timeout.as_secs()
            ));
        }
        thread::sleep(Duration::from_millis(200));
    }
}

// 统一控件激活顺序：导航项优先 Select，按钮优先 Invoke，最后才回退物理点击。
pub fn activate_element(element: &UIElement, prefer_select: bool, label: &str) -> Result<(), String> {
    if prefer_select {
        if let Ok(selection) = element.get_pattern::<UISelectionItemPattern>() {
            if selection.select().is_ok() {
                return Ok(());
            }
        }
    }
    if let Ok(invoke) = element.get_pattern::<UIInvokePattern>() {
        if invoke.invoke().is_ok() {
            return Ok(());
        }
    }
    element
        .click()
        .map_err(|error| format!("点击「{}」失败: {}", label, error))
}

// 启动 PID 优先，只有单实例退出后才回退；同一进程出现多个候选主窗也拒绝猜测。
pub fn find_main_window(
    automation: &UIAutomation,
    launch: &BgiLaunch,
) -> Result<UIElement, String> {
    let started = Instant::now();
    while started.elapsed() < Duration::from_secs(15) {
        if let Some(process_id) = matching_process_id(launch)? {
            let windows = automation
                .create_matcher()
                .control_type(ControlType::Window)
                .depth(2)
                .filter_fn(Box::new(move |element: &UIElement| {
                    let name = normalized_name(&element.get_name().unwrap_or_default());
                    Ok(element.get_process_id().ok() == Some(process_id)
                        && (name.contains("更好的原神") || name.contains("bettergi"))
                        && !name.contains("桌面分身")
                        && !name.contains("virtualdesktop")
                        && !name.contains("childsession"))
                }))
                .timeout(0)
                .find_all()
                .unwrap_or_default();
            match windows.as_slice() {
                [window] => return Ok(window.clone()),
                [] => {}
                _ => return Err("同一 BetterGI 进程匹配到多个主窗口，已停止操作".to_string()),
            }
        }
        thread::sleep(Duration::from_millis(200));
    }
    Err("等待指定安装路径的 BetterGI 主窗口超时（15 秒）".to_string())
}

// 在主窗左侧导航栏定位唯一的首页/启动导航项，严禁匹配主内容区按钮。
fn find_home_nav_item(
    automation: &UIAutomation,
    main_window: &UIElement,
    process_id: u32,
) -> Result<Option<UIElement>, String> {
    let win_rect = main_window
        .get_bounding_rectangle()
        .map_err(|error| format!("读取 BetterGI 主窗区域失败: {}", error))?;
    let walker = automation
        .get_control_view_walker()
        .map_err(|error| format!("读取导航控件树失败: {}", error))?;
    let elements = automation
        .create_matcher()
        .from_ref(main_window)
        .mode(UIMatcherMode::Control)
        .depth(10)
        .filter_fn(Box::new(move |element: &UIElement| {
            Ok(element.get_process_id().ok() == Some(process_id)
                && element.is_enabled().unwrap_or(false)
                && is_visible(element))
        }))
        .timeout(0)
        .find_all()
        .unwrap_or_default();

    let mut candidates: Vec<(UIElement, bool)> = Vec::new();
    for element in elements {
        let Ok(rect) = element.get_bounding_rectangle() else {
            continue;
        };
        if !is_in_left_nav_strip(
            win_rect.get_left(),
            win_rect.get_right(),
            rect.get_left(),
            rect.get_right(),
        ) {
            continue;
        }
        let classname = element.get_classname().unwrap_or_default().to_lowercase();
        let control_type = element.get_control_type().ok();
        let is_self_nav_item = classname.contains("navigationviewitem");
        let mut has_nav_item_ancestor = false;
        let mut has_nav_container_ancestor = false;
        let mut cursor = element.clone();
        for depth in 0..4 {
            let Ok(parent) = walker.get_parent(&cursor) else {
                break;
            };
            if automation
                .compare_elements(&parent, main_window)
                .unwrap_or(true)
                || parent.get_process_id().ok() != Some(process_id)
            {
                break;
            }
            let parent_class = parent.get_classname().unwrap_or_default().to_lowercase();
            let parent_type = parent.get_control_type().ok();
            if depth < 3 && parent_class.contains("navigationviewitem") {
                has_nav_item_ancestor = true;
            }
            if parent_class.contains("navigationview")
                || matches!(
                    parent_type,
                    Some(ControlType::List | ControlType::Menu | ControlType::Tab)
                )
            {
                has_nav_container_ancestor = true;
            }
            cursor = parent;
        }
        let is_typed_nav_item = matches!(
            control_type,
            Some(
                ControlType::ListItem
                    | ControlType::MenuItem
                    | ControlType::TabItem
                    | ControlType::TreeItem
            )
        ) && has_nav_container_ancestor;
        if !(is_self_nav_item || has_nav_item_ancestor || is_typed_nav_item) {
            continue;
        }

        let mut matched_name = is_home_nav_name(&element.get_name().unwrap_or_default());
        if !matched_name && element.get_name().unwrap_or_default().trim().is_empty() {
            let texts = automation
                .create_matcher()
                .from_ref(&element)
                .mode(UIMatcherMode::Control)
                .control_type(ControlType::Text)
                .depth(3)
                .timeout(0)
                .find_all()
                .unwrap_or_default();
            matched_name = texts.iter().any(|text| {
                text.get_process_id().ok() == Some(process_id)
                    && is_home_nav_name(&text.get_name().unwrap_or_default())
            });
        }
        if !matched_name {
            continue;
        }
        let is_preferred = is_self_nav_item;
        if !candidates.iter().any(|(candidate, _)| {
            automation
                .compare_elements(candidate, &element)
                .unwrap_or(false)
        }) {
            candidates.push((element, is_preferred));
        }
    }

    let preferred: Vec<UIElement> = candidates
        .iter()
        .filter(|(_, is_preferred)| *is_preferred)
        .map(|(element, _)| element.clone())
        .collect();
    let final_candidates: Vec<UIElement> = if !preferred.is_empty() {
        preferred
    } else {
        candidates.into_iter().map(|(element, _)| element).collect()
    };
    match final_candidates.as_slice() {
        [] => Ok(None),
        [item] => Ok(Some(item.clone())),
        _ => Err("左侧导航栏匹配到多个首页/启动候选控件，已停止自动切换".to_string()),
    }
}

// 尝试滚入可视区，确保首页被向下滚动时仍能定位到桌面分身卡片按钮。
fn try_scroll_into_view(element: &UIElement) {
    if let Ok(scroll_item) = element.get_pattern::<UIScrollItemPattern>() {
        let _ = scroll_item.scroll_into_view();
        thread::sleep(Duration::from_millis(150));
    }
}

// 单次快速扫描桌面分身卡片内的打开按钮，避免长时间阻塞在深度 UIA 遍历上。
fn try_find_open_button_once(
    automation: &UIAutomation,
    main_window: &UIElement,
) -> Result<Option<UIElement>, String> {
    let process_id = main_window
        .get_process_id()
        .map_err(|error| format!("读取 BetterGI 主窗进程失败: {}", error))?;
    let labels = automation
        .create_matcher()
        .from_ref(main_window)
        .mode(UIMatcherMode::Control)
        .depth(18)
        .filter_fn(Box::new(move |element: &UIElement| {
            Ok(element.get_process_id().ok() == Some(process_id)
                && is_clone_title(&element.get_name().unwrap_or_default()))
        }))
        .timeout(0)
        .find_all()
        .unwrap_or_default();
    let walker = automation
        .get_control_view_walker()
        .map_err(|error| format!("读取卡片父级失败: {}", error))?;
    let mut candidates: Vec<UIElement> = Vec::new();
    for label in labels {
        if !is_visible(&label) {
            try_scroll_into_view(&label);
        }
        let mut container = label;
        for _ in 0..6 {
            let Ok(parent) = walker.get_parent(&container) else {
                break;
            };
            if automation
                .compare_elements(&parent, main_window)
                .unwrap_or(true)
                || parent.get_process_id().ok() != Some(process_id)
            {
                break;
            }
            container = parent;
            let raw_buttons = automation
                .create_matcher()
                .from_ref(&container)
                .mode(UIMatcherMode::Control)
                .depth(6)
                .control_type(ControlType::Button)
                .filter_fn(Box::new(move |element: &UIElement| {
                    Ok(element.get_process_id().ok() == Some(process_id)
                        && element.is_enabled().unwrap_or(false)
                        && matches!(
                            normalized_name(&element.get_name().unwrap_or_default()).as_str(),
                            "打开" | "open"
                        ))
                }))
                .timeout(0)
                .find_all()
                .unwrap_or_default();
            if !raw_buttons.is_empty() {
                let mut visible_buttons = Vec::new();
                for button in raw_buttons {
                    if !is_visible(&button) {
                        try_scroll_into_view(&button);
                    }
                    if is_action_button(&button, process_id) {
                        visible_buttons.push(button);
                    }
                }
                if visible_buttons.len() > 1 {
                    return Err("桌面分身卡片内存在多个打开按钮，无法安全确定目标".to_string());
                }
                if let Some(button) = visible_buttons.first() {
                    if !candidates.iter().any(|candidate| {
                        automation
                            .compare_elements(candidate, button)
                            .unwrap_or(false)
                    }) {
                        candidates.push(button.clone());
                    }
                    break;
                }
            }
        }
    }
    match candidates.as_slice() {
        [button] => Ok(Some(button.clone())),
        [] => Ok(None),
        _ => Err("发现多个桌面分身卡片的打开按钮，已停止操作".to_string()),
    }
}

// 优先短查当前页；未命中时尝试通过左侧导航栏切回启动页/首页后再等待卡片出现。
pub fn find_or_navigate_open_button(
    automation: &UIAutomation,
    main_window: &UIElement,
) -> Result<UIElement, String> {
    let quick_started = Instant::now();
    loop {
        if let Some(button) = try_find_open_button_once(automation, main_window)? {
            return Ok(button);
        }
        if quick_started.elapsed() >= Duration::from_secs(1) {
            break;
        }
        thread::sleep(Duration::from_millis(200));
    }

    let process_id = main_window
        .get_process_id()
        .map_err(|error| format!("读取 BetterGI 主窗进程失败: {}", error))?;
    let mut navigated = false;
    if let Some(nav_item) = find_home_nav_item(automation, main_window, process_id)? {
        activate_element(&nav_item, true, "首页导航项")?;
        navigated = true;
        thread::sleep(Duration::from_millis(400));
    }

    let wait_timeout = if navigated {
        Duration::from_secs(6)
    } else {
        Duration::from_secs(8)
    };
    let wait_started = Instant::now();
    loop {
        if let Some(button) = try_find_open_button_once(automation, main_window)? {
            return Ok(button);
        }
        if wait_started.elapsed() >= wait_timeout {
            if navigated {
                return Err(
                    "已尝试切回启动页/首页，但仍未在桌面分身卡片中找到启用且可见的打开按钮"
                        .to_string(),
                );
            }
            return Err("未在当前页面找到桌面分身卡片的打开按钮，且未能定位左侧首页导航项".to_string());
        }
        thread::sleep(Duration::from_millis(250));
    }
}

// 优先使用上游已定义的 StartButton 标识；限制 Control 模式和浅深度以避开 RDP ActiveX 子树。
pub fn find_connect_button(
    automation: &UIAutomation,
    clone_window: &UIElement,
) -> Result<UIElement, String> {
    let process_id = clone_window
        .get_process_id()
        .map_err(|error| format!("读取桌面分身进程失败: {}", error))?;
    let started = Instant::now();
    loop {
        let buttons = automation
            .create_matcher()
            .from_ref(clone_window)
            .mode(UIMatcherMode::Control)
            .depth(10)
            .control_type(ControlType::Button)
            .filter_fn(Box::new(move |element: &UIElement| {
                let name = normalized_name(&element.get_name().unwrap_or_default());
                Ok(is_action_button(element, process_id)
                    && (element.get_automation_id().unwrap_or_default() == "StartButton"
                        || matches!(name.as_str(), "启动并连接" | "startandconnect")))
            }))
            .timeout(0)
            .find_all()
            .unwrap_or_default();
        let preferred: Vec<&UIElement> = buttons
            .iter()
            .filter(|button| button.get_automation_id().unwrap_or_default() == "StartButton")
            .collect();
        match preferred.as_slice() {
            [button] => return Ok((*button).clone()),
            [] if buttons.len() == 1 => return Ok(buttons[0].clone()),
            [] if buttons.is_empty() => {}
            _ => return Err("桌面分身窗口中存在多个启动并连接候选按钮，已停止操作".to_string()),
        }
        if started.elapsed() >= Duration::from_secs(10) {
            return Err("未找到启用且可见的启动并连接按钮（超时 10 秒）".to_string());
        }
        thread::sleep(Duration::from_millis(250));
    }
}

#[cfg(test)]
mod tests {
    use super::{is_home_nav_name, is_in_left_nav_strip};

    #[test]
    fn home_nav_name_matches_expected_labels_only() {
        assert!(is_home_nav_name("启动"));
        assert!(is_home_nav_name("  首 页  "));
        assert!(is_home_nav_name("Home"));
        assert!(is_home_nav_name("Start"));
        assert!(!is_home_nav_name("启动并连接"));
        assert!(!is_home_nav_name("设置"));
        assert!(!is_home_nav_name("一条龙"));
    }

    #[test]
    fn left_nav_strip_filters_content_area_controls() {
        // 窗口宽 1200：左侧导航条应接受贴近左缘的导航项，拒绝主内容区按钮。
        assert!(is_in_left_nav_strip(100, 1300, 104, 260));
        assert!(is_in_left_nav_strip(100, 1300, 92, 160));
        assert!(!is_in_left_nav_strip(100, 1300, 320, 420));
        assert!(!is_in_left_nav_strip(100, 1300, 104, 520));
        assert!(!is_in_left_nav_strip(100, 100, 100, 140));
        assert!(!is_in_left_nav_strip(100, 1300, 200, 200));
    }
}
