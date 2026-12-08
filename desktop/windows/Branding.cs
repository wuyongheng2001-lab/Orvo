using Microsoft.Win32;

namespace Orvo.Windows;

internal static partial class Branding
{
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
