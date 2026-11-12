using System;
using System.Collections.Generic;
using System.Reflection;
using System.Reflection.Emit;
using BD2.GameNames;
using HarmonyLib;

namespace Bd2BetterExperience.Housing;

internal sealed class RoomPlacementStability : IModule
{
    private static MethodInfo IsHideGetter;

    public string Id => "RoomPlacementStability";
    public string Description => "Handle empty walls safely when placing the first room board skin.";

    public void Install(Harmony harmony)
    {
        Type stateMachine = Game.FindType("MyRoom/<SetupBoardSkinObjectAsync>d__50")
            ?? throw new MissingMemberException("MyRoom board-skin setup state machine is unavailable");
        MethodInfo moveNext = stateMachine.GetMethod("MoveNext", BindingFlags.Instance | BindingFlags.Public | BindingFlags.NonPublic)
            ?? throw new MissingMethodException("MyRoom board-skin setup MoveNext is unavailable");
        Type boardSkin = Game.FindType("MyRoomObjectBoardSkin")
            ?? throw new MissingMemberException("MyRoomObjectBoardSkin is unavailable");
        IsHideGetter = boardSkin.GetGameProperty("IsHide", BindingFlags.Instance | BindingFlags.Public | BindingFlags.NonPublic)?.GetMethod
            ?? throw new MissingMethodException("MyRoomObjectBoardSkin.IsHide is unavailable");
        harmony.Patch(moveNext, transpiler: new HarmonyMethod(typeof(RoomPlacementStability), nameof(NullSafeBoardSkinVisibility)));
        Plugin.Log.LogInfo("MyRoom placement tolerates an empty wall before the first board skin");
    }

    private static bool SafeIsHidden(object boardSkin)
    {
        return boardSkin != null && (bool)IsHideGetter.Invoke(boardSkin, null);
    }

    private static IEnumerable<CodeInstruction> NullSafeBoardSkinVisibility(IEnumerable<CodeInstruction> instructions)
    {
        MethodInfo safeGetter = AccessTools.Method(typeof(RoomPlacementStability), nameof(SafeIsHidden));
        int replaced = 0;
        foreach (CodeInstruction instruction in instructions)
        {
            if (instruction.Calls(IsHideGetter))
            {
                instruction.opcode = OpCodes.Call;
                instruction.operand = safeGetter;
                replaced++;
            }
            yield return instruction;
        }
        if (replaced != 1)
            throw new InvalidOperationException($"MyRoom board-skin visibility shape changed; replaced {replaced} getter(s)");
    }
}
