import Foundation

/// The device limit as the user has typed it, as in the Android app's LimitsForm.kt.
/// Empty means no limit.
public struct DeviceLimit: Equatable, Sendable {
    public var text: String

    public init(_ text: String) { self.text = text }

    private var trimmed: String { text.trimmingCharacters(in: .whitespacesAndNewlines) }

    /// Nil without a limit, and while something is wrong.
    public var devices: Int? { Int(trimmed).flatMap { Pairing.deviceLimits.contains($0) ? $0 : nil } }

    public var isWrong: Bool { !trimmed.isEmpty && devices == nil }
}
