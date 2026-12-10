using System;
using System.IO;
using BD2.GameNames;
using BDNetwork;
using HarmonyLib;

namespace Bd2CaptureEnvironment;

internal static class SharedGameData
{
    private static string archiveUrl;
    private static string sizeUrl;

    internal static void Install(Harmony harmony, string root)
    {
        string config = Path.Combine(root, "BepInEx", "config", "bd2.capture-resources.txt");
        if (!File.Exists(config))
            return;

        string release = Path.Combine(File.ReadAllText(config).Trim(), "GameData", Bd2Build.Versions.GameData, "release");
        var archive = new FileInfo(Path.Combine(release, "common-dbdata.bin"));
        string size = Path.Combine(release, "common-dbdata.info");
        if (!long.TryParse(File.ReadAllText(size), out long expected) || expected <= 0 || archive.Length != expected)
            throw new InvalidDataException("Shared capture GameData archive size does not match its metadata");

        archiveUrl = new Uri(archive.FullName).AbsoluteUri;
        sizeUrl = new Uri(Path.GetFullPath(size)).AbsoluteUri;
        harmony.Patch(Game.Method<NetworkManager>(network => network.GetGameDataURL()),
            postfix: new HarmonyMethod(typeof(SharedGameData), nameof(UseSharedArchive)));
        harmony.Patch(Game.Method<NetworkManager>(network => network.GetGameDataVersionURL()),
            postfix: new HarmonyMethod(typeof(SharedGameData), nameof(UseSharedSize)));
    }

    private static void UseSharedArchive(ref string __result)
    {
        if (CdnInfo.GameDataVersion == Bd2Build.Versions.GameData)
            __result = archiveUrl;
    }

    private static void UseSharedSize(ref string __result)
    {
        if (CdnInfo.GameDataVersion == Bd2Build.Versions.GameData)
            __result = sizeUrl;
    }
}
