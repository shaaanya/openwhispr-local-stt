import AppKit
// Event-driven (no polling): start server.py when the watched app launches, stop it when it quits.
let env = ProcessInfo.processInfo.environment
let app = env["WATCH_APP"] ?? "OpenWhispr"
let dir = env["STT_DIR"] ?? NSHomeDirectory() + "/.local/share/openwhispr-local-stt"
var srv: Process?
func running() -> Bool { NSWorkspace.shared.runningApplications.contains { $0.localizedName == app } }
func start() {
  if srv?.isRunning == true { return }
  let p = Process()
  p.executableURL = URL(fileURLWithPath: "/usr/bin/env")
  p.arguments = ["uv", "run", "--with", "transcribe-cpp", "python", "server.py"]
  p.currentDirectoryURL = URL(fileURLWithPath: dir)
  try? p.run(); srv = p
}
func stop() { srv?.terminate(); srv = nil }
func name(_ n: Notification) -> String? { (n.userInfo?[NSWorkspace.applicationUserInfoKey] as? NSRunningApplication)?.localizedName }
let nc = NSWorkspace.shared.notificationCenter
nc.addObserver(forName: NSWorkspace.didLaunchApplicationNotification, object: nil, queue: .main) { if name($0) == app { start() } }
nc.addObserver(forName: NSWorkspace.didTerminateApplicationNotification, object: nil, queue: .main) { if name($0) == app { stop() } }
signal(SIGTERM) { _ in stop(); exit(0) }
if running() { start() }
RunLoop.main.run()
