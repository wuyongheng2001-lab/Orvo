using Microsoft.Win32;
using System.Text.RegularExpressions;

namespace Cage.Windows;

internal static class Branding
{
    public const string Name = "Orvo";
    public const string ChineseName = "序间";
    public const string DisplayName = "Orvo · 序间";

    // Keep translation keys and compatibility filenames stable; substitute
    // the display name before formatting dynamic paths and user data.
    public static string Message(string value) => Regex.Replace(
        Regex.Replace(value, @"(?<![A-Za-z0-9_./\\-])Cage Agents(?![A-Za-z0-9_])", Name),
        @"(?<![A-Za-z0-9_./\\-])Cage(?![A-Za-z0-9_]|\.[A-Za-z])", Name);

    public static Icon TrayIcon()
    {
        bool dark;
        try
        {
            dark = Registry.GetValue(@"HKEY_CURRENT_USER\Software\Microsoft\Windows\CurrentVersion\Themes\Personalize",
                "SystemUsesLightTheme", 1) is int light && light == 0;
        }
        catch (Exception error) when (error is System.Security.SecurityException or UnauthorizedAccessException or IOException)
        { dark = false; }
        using var stream = typeof(Branding).Assembly.GetManifestResourceStream(dark ? "Orvo.TrayDark.ico" : "Orvo.TrayLight.ico")
            ?? throw new IOException("Orvo tray icon is missing");
        using var icon = new Icon(stream);
        return (Icon)icon.Clone();
    }
}
