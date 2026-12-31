import AVFoundation
import SwiftUI

/// The camera, until it sees a QR code.
struct ScannerView: View {
    let found: (String) -> Void
    @Environment(\.dismiss) private var dismiss
    @State private var allowed: Bool?

    var body: some View {
        NavigationStack {
            Group {
                if AVCaptureDevice.default(for: .video) == nil {
                    ContentUnavailableView("No camera", systemImage: "camera")
                } else if allowed == false {
                    ContentUnavailableView {
                        Label("The camera is off", systemImage: "camera")
                    } description: {
                        Text("Allow the camera for Tether Utility in iOS's settings, or paste the pairing text.")
                    } actions: {
                        Link("Open Settings", destination: URL(string: UIApplication.openSettingsURLString)!)
                    }
                } else if allowed == true {
                    CameraView(found: found).ignoresSafeArea()
                }
            }
            .navigationTitle("Scan QR code")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar { Button("Cancel") { dismiss() } }
            .task { allowed = await AVCaptureDevice.requestAccess(for: .video) }
        }
    }
}

private struct CameraView: UIViewRepresentable {
    let found: (String) -> Void

    func makeUIView(context: Context) -> Preview { Preview(found) }
    func updateUIView(_ view: Preview, context: Context) {}
    static func dismantleUIView(_ view: Preview, coordinator: ()) { view.stop() }

    final class Preview: UIView, AVCaptureMetadataOutputObjectsDelegate {
        override static var layerClass: AnyClass { AVCaptureVideoPreviewLayer.self }

        private let camera = Camera()
        private var found: ((String) -> Void)?

        init(_ found: @escaping (String) -> Void) {
            self.found = found
            super.init(frame: .zero)
            let preview = layer as! AVCaptureVideoPreviewLayer
            preview.session = camera.session
            preview.videoGravity = .resizeAspectFill
            camera.start(self)
        }

        @available(*, unavailable) required init?(coder: NSCoder) { fatalError() }

        func stop() { camera.stop() }

        // On the main queue, as asked for below.
        nonisolated func metadataOutput(
            _ output: AVCaptureMetadataOutput, didOutput objects: [AVMetadataObject], from connection: AVCaptureConnection
        ) {
            let text = objects.lazy.compactMap { ($0 as? AVMetadataMachineReadableCodeObject)?.stringValue }.first
            MainActor.assumeIsolated {
                guard let text, let found else { return }
                self.found = nil // one code is enough
                camera.stop()
                found(text)
            }
        }
    }

    /// Starting and stopping takes a while, so it does not happen on the main thread.
    private final class Camera: @unchecked Sendable {
        let session = AVCaptureSession()
        private let queue = DispatchQueue(label: "camera")

        func start(_ delegate: any AVCaptureMetadataOutputObjectsDelegate) {
            guard let device = AVCaptureDevice.default(for: .video),
                  let input = try? AVCaptureDeviceInput(device: device), session.canAddInput(input) else { return }
            let output = AVCaptureMetadataOutput()
            session.addInput(input)
            guard session.canAddOutput(output) else { return }
            session.addOutput(output)
            output.setMetadataObjectsDelegate(delegate, queue: .main)
            output.metadataObjectTypes = [.qr]
            queue.async { [self] in session.startRunning() }
        }

        func stop() { queue.async { [self] in session.stopRunning() } }
    }
}
