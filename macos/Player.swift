import AVFoundation
import AVKit
import AppKit

struct Request: Decodable {
  let Video: URL
  let Title: String
  let Fullscreen: Bool
}

@MainActor final class Playback: NSObject, NSApplicationDelegate, NSWindowDelegate {
  let request: Request
  let player = AVPlayer()
  let view = AVPlayerView()
  let window = NSWindow(
    contentRect: NSRect(x: 0, y: 0, width: 960, height: 540),
    styleMask: [.titled, .closable, .miniaturizable, .resizable], backing: .buffered, defer: false)
  let check = Int(ProcessInfo.processInfo.environment["GOPHERTUBE_SMOKE"] ?? "")
  var status: NSKeyValueObservation?
  var observer: Any?
  var hideControls: Timer?
  // AVKit's floating timeline refreshes even when it appears faded out.
  // Detach the controls when idle rather than polling playback time.
  func showControls() {
    if view.controlsStyle == .none { view.controlsStyle = .floating }
    if let hideControls, hideControls.isValid {
      hideControls.fireDate = Date(timeIntervalSinceNow: 2.5)
      return
    }
    hideControls = Timer.scheduledTimer(withTimeInterval: 2.5, repeats: false) { [weak self] _ in
      MainActor.assumeIsolated { self?.view.controlsStyle = .none }
    }
  }
  var started = false
  var sought = false
  init(_ request: Request) { self.request = request }
  func fail() {
    let code = (player.currentItem?.error as NSError?)?.code ?? 0
    fputs("GopherTube: native playback failed (\(code)).\n", stderr)
    exit(2)
  }
  func applicationDidFinishLaunching(_ note: Notification) {
    window.title = request.Title
    window.isReleasedWhenClosed = false
    window.delegate = self
    window.contentView = view
    window.center()
    view.controlsStyle = .none
    window.acceptsMouseMovedEvents = true
    NSEvent.addLocalMonitorForEvents(matching: [.mouseMoved, .leftMouseDown, .leftMouseDragged]) {
      [weak self] event in
      if event.window == self?.view.window { self?.showControls() }
      return event
    }
    view.showsFullScreenToggleButton = true
    view.player = player
    window.makeKeyAndOrderFront(nil)
    NSApp.activate(ignoringOtherApps: true)
    if request.Fullscreen { window.toggleFullScreen(nil) }
    let item = AVPlayerItem(url: request.Video)
    item.preferredForwardBufferDuration = ProcessInfo.processInfo.isLowPowerModeEnabled ? 6 : 12
    item.canUseNetworkResourcesForLiveStreamingWhilePaused = false
    status = item.observe(\.status, options: [.new]) { [weak self] item, _ in
      if item.status == .failed { DispatchQueue.main.async { self?.fail() } }
    }
    NotificationCenter.default.addObserver(
      self, selector: #selector(ended), name: AVPlayerItem.didPlayToEndTimeNotification,
      object: item)
    NotificationCenter.default.addObserver(
      self, selector: #selector(failed), name: AVPlayerItem.failedToPlayToEndTimeNotification,
      object: item)
    player.isMuted = check != nil
    player.replaceCurrentItem(with: item)
    observer = player.addPeriodicTimeObserver(
      forInterval: CMTime(seconds: 0.5, preferredTimescale: 600), queue: .main
    ) { [weak self] time in
      MainActor.assumeIsolated { self?.progress(time.seconds) }
    }
    DispatchQueue.main.asyncAfter(deadline: .now() + 20) { [weak self] in
      guard let self else { return }
      if self.check != nil || (!self.started && self.player.timeControlStatus != .paused) {
        self.fail()
      }
    }
    NSEvent.addLocalMonitorForEvents(matching: .keyDown) { [weak self] event in
      guard let self else { return event }
      switch event.charactersIgnoringModifiers {
      case "q":
        self.window.close()
        return nil
      case " ":
        self.showControls()
        if self.player.rate == 0 { self.player.play() } else { self.player.pause() }
        return nil
      case "f":
        self.window.toggleFullScreen(nil)
        return nil
      default: return event
      }
    }
    player.play()
  }
  func progress(_ seconds: Double) {
    guard seconds > 0.1, let item = player.currentItem else { return }
    started = true
    guard let check else {
      if let observer {
        player.removeTimeObserver(observer)
        self.observer = nil
      }
      return
    }
    if seconds > 1.5 && !sought {
      sought = true
      player.seek(to: CMTime(seconds: 30, preferredTimescale: 600))
      return
    }
    if sought && seconds > 31 && player.timeControlStatus == .playing && view.isReadyForDisplay {
      let audio = item.tracks.contains { $0.isEnabled && $0.assetTrack?.mediaType == .audio }
      let height = Int(item.presentationSize.height)
      fputs(
        "Native playback: \(height)p, audio=\(audio), position=\(seconds), duration=\(item.duration.seconds)\n",
        stderr)
      guard height == check && audio else { exit(2) }
      exit(0)
    }
  }
  @objc nonisolated func ended() {
    DispatchQueue.main.async {
      if self.check != nil { self.fail() }
      self.window.close()
    }
  }
  @objc nonisolated func failed() {
    DispatchQueue.main.async { self.fail() }
  }
  func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
    if check != nil { fail() }
    return .terminateNow
  }
  func windowWillClose(_ note: Notification) {
    player.pause()
    NSApp.terminate(nil)
  }
  func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool { true }
}

let app = NSApplication.shared
guard
  let request = try? JSONDecoder().decode(
    Request.self, from: FileHandle.standardInput.readDataToEndOfFile())
else { exit(2) }
let playback = Playback(request)
app.setActivationPolicy(.regular)
app.delegate = playback
app.run()
