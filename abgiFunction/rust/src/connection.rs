//! 只读核对 Windows 子会话与目标 RDP 窗口，避免把按钮触发成功当成连接成功。

use std::ffi::c_void;
use std::mem::size_of;
use std::thread;
use std::time::{Duration, Instant};
use uiautomation::core::UIMatcherMode;
use uiautomation::{UIAutomation, UIElement};

// 上游连接等待上限为 60 秒，这里额外预留界面刷新和系统调度时间。
const CONNECTION_TIMEOUT: Duration = Duration::from_secs(75);
const POLL_INTERVAL: Duration = Duration::from_millis(500);
const WTS_ACTIVE: i32 = 0;
const ERROR_NOT_FOUND: i32 = 1168;

// 与 Windows SDK 的 RECT 和 WTSINFOW 保持 C 布局，不依赖未公开的 RDP 内存结构。
#[repr(C)]
#[derive(Default)]
struct NativeRect {
    left: i32,
    top: i32,
    right: i32,
    bottom: i32,
}

#[repr(C)]
#[derive(Clone, Copy)]
struct NativeSessionInfo {
    state: i32,
    session_id: u32,
    incoming_bytes: u32,
    outgoing_bytes: u32,
    incoming_frames: u32,
    outgoing_frames: u32,
    incoming_compressed_bytes: u32,
    outgoing_compressed_bytes: u32,
    station_name: [u16; 32],
    domain: [u16; 17],
    user_name: [u16; 21],
    connect_time: i64,
    disconnect_time: i64,
    last_input_time: i64,
    logon_time: i64,
    current_time: i64,
}

// Windows x64 的公开 WTSINFOW 布局固定为 216 字节，编译时阻止字段布局漂移。
#[cfg(target_pointer_width = "64")]
const _: [(); 216] = [(); size_of::<NativeSessionInfo>()];

// 所有原生调用仅查询状态，不启用、注销、切换或修改 Windows 会话。
#[link(name = "wtsapi32")]
extern "system" {
    fn WTSGetChildSessionId(session_id: *mut u32) -> i32;
    fn WTSQuerySessionInformationW(
        server: isize,
        session_id: u32,
        info_class: i32,
        buffer: *mut *mut u16,
        bytes_returned: *mut u32,
    ) -> i32;
    fn WTSFreeMemory(memory: *mut c_void);
}

#[link(name = "kernel32")]
extern "system" {
    fn ProcessIdToSessionId(process_id: u32, session_id: *mut u32) -> i32;
}

#[link(name = "user32")]
extern "system" {
    fn EnumChildWindows(
        parent: isize,
        callback: unsafe extern "system" fn(isize, isize) -> i32,
        parameter: isize,
    ) -> i32;
    fn GetWindowTextW(window: isize, text: *mut u16, maximum_count: i32) -> i32;
    fn GetWindowRect(window: isize, rect: *mut NativeRect) -> i32;
    fn GetWindowThreadProcessId(window: isize, process_id: *mut u32) -> u32;
    fn IsWindow(window: isize) -> i32;
    fn IsWindowVisible(window: isize) -> i32;
}

// 会话连接时间用于区分同一 ID 的本次重连与一直存在的旧活动会话。
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
struct SessionState {
    id: u32,
    state: i32,
    connect_time: i64,
}

#[derive(Clone, Debug, Default)]
struct Observation {
    session: Option<SessionState>,
    input_window: Option<isize>,
    session_error: Option<String>,
    ui_status: Option<String>,
    ui_connected: bool,
    ui_connecting: bool,
    ui_disconnected: bool,
}

impl Observation {
    // 必须同时有 Windows 活动子会话和当前目标窗口内的可见 RDP 输入窗口。
    fn has_dual_evidence(&self) -> bool {
        self.session
            .is_some_and(|session| session.state == WTS_ACTIVE)
            && self.input_window.is_some()
            && !self.ui_connecting
            && !self.ui_disconnected
    }

    // 最后观测保留原始会话状态与连接时间，便于区分未创建、正在连接及查询失败。
    fn describe(&self) -> String {
        let session = self
            .session
            .map(|session| {
                format!(
                    "子会话={}，WTS状态={}，连接时间={}",
                    session.id, session.state, session.connect_time
                )
            })
            .unwrap_or_else(|| "未发现可用子会话".to_string());
        format!(
            "{}，可见RDP输入窗口={}，界面状态={}（已连接={}，连接中={}，未连接={}），会话查询={}",
            session,
            self.input_window
                .map(|handle| format!("0x{:X}", handle))
                .unwrap_or_else(|| "无".to_string()),
            self.ui_status.as_deref().unwrap_or("未暴露"),
            self.ui_connected,
            self.ui_connecting,
            self.ui_disconnected,
            self.session_error.as_deref().unwrap_or("正常"),
        )
    }
}

// 监视器绑定目标 HWND、进程和父会话，避免误用其他 BetterGI 窗口的状态。
pub(crate) struct ConnectionMonitor {
    window_handle: isize,
    process_id: u32,
    parent_session_id: u32,
    before: Observation,
}

impl ConnectionMonitor {
    // 在点击之前记录基线；Windows 子会话查询失败也会保留在后续诊断中。
    pub(crate) fn capture_before(window: &UIElement) -> Result<Self, String> {
        let window_handle = window
            .get_native_window_handle()
            .map_err(|error| format!("读取桌面分身窗口句柄失败: {}", error))?
            .into();
        let process_id = window
            .get_process_id()
            .map_err(|error| format!("读取桌面分身进程失败: {}", error))?;
        let parent_session_id = process_session_id(std::process::id())?;
        if process_session_id(process_id)? != parent_session_id {
            return Err(
                "目标 BetterGI 与当前程序不在同一 Windows 会话，无法确认其桌面分身连接".to_string(),
            );
        }
        let mut monitor = Self {
            window_handle,
            process_id,
            parent_session_id,
            before: Observation::default(),
        };
        monitor.before = monitor.observe()?;
        Ok(monitor)
    }

    // 已有连接同样连续核对两轮；成功时调用方应直接返回，避免再次点击启动。
    pub(crate) fn is_confirmed_connected(
        &mut self,
        automation: &UIAutomation,
        window: &UIElement,
    ) -> Result<bool, String> {
        self.before = self.observe_with_ui(automation, window).map_err(|error| {
            format!(
                "连接验证失败: {}；最后观测: {}",
                error,
                self.before.describe()
            )
        })?;
        if !self.before.has_dual_evidence() || !self.before.ui_connected {
            return Ok(false);
        }
        thread::sleep(POLL_INTERVAL);
        let current = self.observe_with_ui(automation, window).map_err(|error| {
            format!(
                "连接验证失败: {}；最后观测: {}",
                error,
                self.before.describe()
            )
        })?;
        let confirmed = current.has_dual_evidence()
            && current.ui_connected
            && current.session.map(|session| session.id)
                == self.before.session.map(|session| session.id);
        self.before = current;
        Ok(confirmed)
    }

    // 点击成功仅代表命令已送出，必须等待会话和当前 RDP 窗口的独立证据稳定。
    pub(crate) fn wait_for_connection(
        &mut self,
        automation: &UIAutomation,
        window: &UIElement,
    ) -> Result<(), String> {
        let started = Instant::now();
        let mut stable_session = None;
        let mut saw_session_transition = false;
        let mut last = self.before.clone();
        loop {
            let current = self.observe_with_ui(automation, window).map_err(|error| {
                format!("连接验证失败: {}；最后观测: {}", error, last.describe())
            })?;
            saw_session_transition |= session_transitioned(&self.before, &current)
                || session_transitioned(&last, &current);
            if connection_candidate(&current, saw_session_transition) {
                let session_id = current.session.map(|session| session.id);
                if stable_session == session_id {
                    return Ok(());
                }
                stable_session = session_id;
            } else {
                stable_session = None;
            }
            last = current;
            if started.elapsed() >= CONNECTION_TIMEOUT {
                return Err(format!(
                    "已触发「启动并连接」，但 {} 秒内未能确认桌面分身连接成功；最后观测: {}。如有环境检查或兼容性确认弹窗，请手动处理后重试",
                    CONNECTION_TIMEOUT.as_secs(),
                    last.describe(),
                ));
            }
            thread::sleep(POLL_INTERVAL);
        }
    }

    // 每轮重验 HWND 所属进程，句柄关闭或复用时立即停止，避免误读其他窗口。
    fn observe(&self) -> Result<Observation, String> {
        let mut current_process_id = 0;
        if unsafe { IsWindow(self.window_handle) } == 0
            || unsafe { GetWindowThreadProcessId(self.window_handle, &mut current_process_id) } == 0
            || current_process_id != self.process_id
        {
            return Err("桌面分身窗口已关闭或窗口所属进程已变化".to_string());
        }
        let (session, session_error) = match query_child_session(self.parent_session_id) {
            Ok(session) => (session, None),
            Err(error) => (None, Some(error)),
        };
        Ok(Observation {
            session,
            session_error,
            input_window: find_rdp_input_window(self.window_handle, self.process_id),
            ..Observation::default()
        })
    }

    // 只读取当前窗口中的精确状态文字；隐藏状态可能不暴露，不能把缺失当成成功。
    fn observe_with_ui(
        &self,
        automation: &UIAutomation,
        window: &UIElement,
    ) -> Result<Observation, String> {
        let mut observation = self.observe()?;
        if let Ok(elements) = automation
            .create_matcher()
            .from_ref(window)
            .mode(UIMatcherMode::Raw)
            .depth(18)
            .timeout(0)
            .find_all()
        {
            for element in elements {
                if element.get_process_id().ok() != Some(self.process_id) {
                    continue;
                }
                for text in [element.get_name(), element.get_help_text()]
                    .into_iter()
                    .flatten()
                {
                    apply_ui_status(&mut observation, &text);
                }
            }
        }
        Ok(observation)
    }
}

// 精确比较独立状态片段，不把“连接成功后”之类说明文字当成成功；正负冲突时保守拒绝。
fn apply_ui_status(observation: &mut Observation, text: &str) {
    for part in text.split('|') {
        let normalized: String = part
            .chars()
            .filter(|character| !character.is_whitespace())
            .map(|character| if character == '：' { ':' } else { character })
            .collect();
        match normalized.as_str() {
            "RDP已连接" | "RDP:已连接" | "桌面分身已连接" => {
                observation.ui_connected = true;
                observation.ui_status = Some(part.trim().to_string());
            }
            "RDP正在连接" | "RDP:正在连接" | "正在连接桌面分身" => {
                observation.ui_connecting = true;
                observation.ui_status = Some(part.trim().to_string());
            }
            "RDP连接失败"
            | "RDP未连接"
            | "RDP:未连接"
            | "RDP已断开"
            | "RDP:已断开"
            | "正在断开RDP"
            | "桌面分身尚未启动"
            | "桌面分身已启动，等待连接"
            | "正在关闭桌面分身" => {
                observation.ui_disconnected = true;
                if observation.ui_status.is_none() {
                    observation.ui_status = Some(part.trim().to_string());
                }
            }
            _ => {}
        }
    }
}

// 只把状态值实际改变算作转换；相同的非活动状态不能成为后续连接成功的证据。
fn session_transitioned(before: &Observation, current: &Observation) -> bool {
    // 查询失败不能当成“原来没有会话”，否则权限恢复时会把旧会话误判为新建。
    if before.session_error.is_some() || current.session_error.is_some() {
        return false;
    }
    match (before.session, current.session) {
        (Some(previous), Some(now)) => {
            previous.id != now.id
                || previous.state != now.state
                || (previous.connect_time > 0 && now.connect_time > previous.connect_time)
        }
        (None, Some(_)) | (Some(_), None) => true,
        _ => false,
    }
}

fn connection_candidate(current: &Observation, saw_session_transition: bool) -> bool {
    current.has_dual_evidence() && (saw_session_transition || current.ui_connected)
}

// 进程所在会话必须可读，不能拿主会话或其他用户会话冒充目标子会话。
fn process_session_id(process_id: u32) -> Result<u32, String> {
    let mut session_id = u32::MAX;
    if unsafe { ProcessIdToSessionId(process_id, &mut session_id) } == 0 {
        return Err(format!(
            "读取进程 {} 的 Windows 会话失败: {}",
            process_id,
            std::io::Error::last_os_error()
        ));
    }
    Ok(session_id)
}

// 使用公开 WTSINFOW 一次读取连接态和连接时间，返回的系统内存始终由 WTS 释放。
fn query_child_session(parent_session_id: u32) -> Result<Option<SessionState>, String> {
    let mut session_id = u32::MAX;
    if unsafe { WTSGetChildSessionId(&mut session_id) } == 0 {
        let error = std::io::Error::last_os_error();
        return if error.raw_os_error() == Some(ERROR_NOT_FOUND) {
            Ok(None)
        } else {
            Err(format!("读取子会话 ID 失败: {}", error))
        };
    }
    if session_id == u32::MAX {
        return Ok(None);
    }
    if session_id == parent_session_id {
        return Err("系统返回的子会话 ID 与当前主会话相同".to_string());
    }
    let mut buffer = std::ptr::null_mut();
    let mut bytes_returned = 0;
    if unsafe { WTSQuerySessionInformationW(0, session_id, 24, &mut buffer, &mut bytes_returned) }
        == 0
    {
        let error = std::io::Error::last_os_error();
        if !buffer.is_null() {
            unsafe { WTSFreeMemory(buffer.cast()) };
        }
        return Err(format!("读取子会话 {} 连接状态失败: {}", session_id, error));
    }
    if buffer.is_null() || (bytes_returned as usize) < size_of::<NativeSessionInfo>() {
        if !buffer.is_null() {
            unsafe { WTSFreeMemory(buffer.cast()) };
        }
        return Err("Windows 返回的子会话状态数据不完整".to_string());
    }
    let info = unsafe { std::ptr::read_unaligned(buffer.cast::<NativeSessionInfo>()) };
    unsafe { WTSFreeMemory(buffer.cast()) };
    if info.session_id != session_id {
        return Err("Windows 返回的子会话状态 ID 不一致".to_string());
    }
    Ok(Some(SessionState {
        id: session_id,
        state: info.state,
        connect_time: info.connect_time,
    }))
}

// RDP 输入窗口名称取自上游的输入焦点定位逻辑，仅作为宿主证据而非连接态本身。
fn find_rdp_input_window(parent: isize, process_id: u32) -> Option<isize> {
    struct SearchContext {
        process_id: u32,
        found: Option<isize>,
    }

    // 枚举范围严格限制在当前分身 HWND 内，并排除隐藏、零面积及跨进程子窗口。
    unsafe extern "system" fn inspect_window(window: isize, parameter: isize) -> i32 {
        let context = &mut *(parameter as *mut SearchContext);
        let mut owner_process_id = 0;
        let mut rect = NativeRect::default();
        if IsWindowVisible(window) == 0
            || GetWindowThreadProcessId(window, &mut owner_process_id) == 0
            || owner_process_id != context.process_id
            || GetWindowRect(window, &mut rect) == 0
            || rect.right <= rect.left
            || rect.bottom <= rect.top
        {
            return 1;
        }
        let mut text = [0u16; 128];
        let length = GetWindowTextW(window, text.as_mut_ptr(), text.len() as i32);
        if length > 0
            && String::from_utf16_lossy(&text[..length as usize]) == "Input Capture Window"
        {
            context.found = Some(window);
            return 0;
        }
        1
    }

    let mut context = SearchContext {
        process_id,
        found: None,
    };
    unsafe {
        EnumChildWindows(
            parent,
            inspect_window,
            (&mut context as *mut SearchContext) as isize,
        );
    }
    context.found
}
