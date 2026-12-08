namespace Orvo.Windows;

internal static partial class Branding
{
    public const string Name = "Orvo";
    public const string DisplayName = "Orvo";

    // Messages already carry the product name from the source catalogs.
    public static string Message(string value) => value;
}
