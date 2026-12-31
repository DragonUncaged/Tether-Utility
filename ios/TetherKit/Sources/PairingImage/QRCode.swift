import CoreImage
import CoreImage.CIFilterBuiltins
import TetherKit

extension Pairing {
    /// The QR code for `encoded()`, one pixel per module and without a margin.
    public func qrCode() -> CGImage? {
        guard let text = try? encoded() else { return nil }
        let filter = CIFilter.qrCodeGenerator()
        filter.message = Data(text.utf8)
        filter.correctionLevel = "M"
        guard let image = filter.outputImage else { return nil }
        return CIContext().createCGImage(image, from: image.extent)
    }
}
