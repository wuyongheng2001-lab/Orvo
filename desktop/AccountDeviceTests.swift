import Foundation
import Security
import LocalAuthentication

@main
enum AccountDeviceTests {
    static func check(_ value: Bool, line: UInt = #line) throws {
        if !value { throw OrvoAccountError("AccountDeviceTests failed at line \(line)") }
    }
    static func main() throws {
        let source = "orvo-account-test-" + UUID().uuidString
        let destination = "orvo-account-test-" + UUID().uuidString
        let credential = ["id": UUID().uuidString, "secret": UUID().uuidString]
        let kinds = CommandLine.arguments.contains("--biometric") ? ["automatic", "biometric"] : ["automatic"]
        // The default test binary is ad hoc; --biometric signs the test app
        // with the same entitlements as a provisioned Orvo build.
        let biometricStatus = OrvoAccountKeychain.status(binding: source, kind: "biometric", expectedID: nil)
        try check(biometricStatus == (kinds.contains("biometric") ? "disabled" : "unsupported"))
        for kind in kinds {
            defer {
                try? OrvoAccountKeychain.remove(binding: source, kind: kind)
                try? OrvoAccountKeychain.remove(binding: destination, kind: kind)
            }
            let present = kind == "biometric" ? ["available", "authentication_required"] : ["available"]
            try OrvoAccountKeychain.store(credential, binding: source, kind: kind)
            try check(present.contains(OrvoAccountKeychain.status(binding: source, kind: kind, expectedID: credential["id"])))
            // The same server record at a new directory must not inherit the
            // old path's enrollment. Checking metadata must not prompt.
            try check(OrvoAccountKeychain.status(binding: destination, kind: kind, expectedID: credential["id"]) == "missing")
            let mismatched = OrvoAccountKeychain.status(binding: source, kind: kind, expectedID: "other-id")
            try check(mismatched == "missing" || (kind == "biometric" && mismatched == "authentication_required"))
            try check(OrvoAccountKeychain.status(binding: source, kind: kind, expectedID: nil) == "disabled")
            try OrvoAccountKeychain.store(credential, binding: destination, kind: kind)
            try check(present.contains(OrvoAccountKeychain.status(binding: destination, kind: kind, expectedID: credential["id"])))
            if kind == "automatic" {
                let read = try OrvoAccountKeychain.read(binding: destination, kind: kind)
                try check(read["id"] as? String == credential["id"])
                try check(read["secret"] as? String == credential["secret"])
            }
            try OrvoAccountKeychain.remove(binding: destination, kind: kind)
            try check(OrvoAccountKeychain.status(binding: destination, kind: kind, expectedID: credential["id"]) == "missing")
            print("PASS: \(kind) binding, migration, metadata/authentication status, re-enrollment and removal")
        }
        // A legacy item without ID metadata remains compatible at its binding.
        try check(OrvoAccountKeychain.availability(status: errSecSuccess, attributes: [:], expectedID: "legacy", kind: "automatic") == "available")
        for error in [errSecInteractionNotAllowed, errSecNotAvailable, errSecMissingEntitlement, errSecAuthFailed, errSecUserCanceled] {
            try check(OrvoAccountKeychain.availability(status: error, attributes: nil, expectedID: "id", kind: "automatic") == "unavailable")
        }
        print("PASS: legacy metadata and transient/permission errors are not treated as missing credentials")
    }
}
