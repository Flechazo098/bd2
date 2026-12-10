using System;
using System.Collections;
using System.Collections.Generic;
using System.Reflection;
using BDNetwork;
using BD2.GameNames;
using HarmonyLib;
using Proto.Net;

namespace Bd2FBattle;

internal static class BackgroundBattleSync
{
    private const BindingFlags StaticPrivate = BindingFlags.Static | BindingFlags.NonPublic;
    private const BindingFlags InstanceFields = BindingFlags.Instance | BindingFlags.Public | BindingFlags.NonPublic;
    private static readonly Type Manager = typeof(BackgroundBattleManager);
    private static FieldInfo contextsField;
    private static FieldInfo dataField;
    private static Type contextType;
    private static MethodInfo initializeSeason;
    private static MethodInfo requestStatus;
    private static Func<ItemBaseInfo, int> rewardType;
    private static bool restored;

    internal static void Install(Harmony harmony)
    {
        contextsField = Manager.GetGameField("_battleContexts", StaticPrivate) ??
            throw new MissingFieldException(Manager.Name, "_battleContexts");
        contextType = contextsField.FieldType.GetGenericArguments()[1];
        foreach (FieldInfo field in contextType.GetFields(InstanceFields))
        {
            if (field.FieldType == typeof(BackgroundBattleManager.BattleData))
                dataField = field;
        }
        if (dataField == null) throw new MissingFieldException(contextType.Name, "BattleData");
        initializeSeason = Manager.GetGameMethod("InitializeBattleSeason", StaticPrivate) ??
            throw new MissingMethodException(Manager.Name, "InitializeBattleSeason");
        requestStatus = Manager.GetGameMethod("RequestStatus", StaticPrivate) ??
            throw new MissingMethodException(Manager.Name, "RequestStatus");
        PropertyInfo itemType = typeof(ItemBaseInfo).GetGameProperty("ItemType", BindingFlags.Instance | BindingFlags.Public) ??
            throw new MissingMemberException(nameof(ItemBaseInfo), "ItemType");
        rewardType = (Func<ItemBaseInfo, int>)itemType.GetGetMethod().CreateDelegate(typeof(Func<ItemBaseInfo, int>));

        harmony.Patch(Game.Method(() => BackgroundBattleManager.Reset()),
            postfix: new HarmonyMethod(typeof(BackgroundBattleSync), nameof(Reset)));
        harmony.Patch(Game.Method<BattleBannerLayout>(layout => layout.SetBattleBanner()),
            postfix: new HarmonyMethod(typeof(BackgroundBattleSync), nameof(Restore)));
        harmony.Patch(Game.Method(() => CommonPacket.SendBackgroundBattleCancelRequest(default, null, null)),
            prefix: new HarmonyMethod(typeof(BackgroundBattleSync), nameof(SyncCancel)));
    }

    private static void Reset() => restored = false;

    private static void Restore()
    {
        if (restored || CommonPacket.UserInfo == null || CommonPacket.UserInfo.OwnerIndex <= 0) return;
        restored = true;
        var contexts = (IDictionary)contextsField.GetValue(null);
        foreach (Define_BattleModeType mode in BackgroundBattleManager.SupportedBattleModes)
        {
            if (contexts.Contains(mode)) continue;
            try
            {
                object context = Activator.CreateInstance(contextType, true);
                dataField.SetValue(context, new BackgroundBattleManager.BattleData
                {
                    ProcessState = BackgroundBattleManager.EProcessState.Starting
                });
                contexts.Add(mode, context);
                initializeSeason.Invoke(null, [mode, context]);
                requestStatus.Invoke(null, [mode, context]);
            }
            catch (Exception error)
            {
                contexts.Remove(mode);
                Plugin.Log.LogWarning($"Background battle status recovery failed for {mode}: {error.GetBaseException().Message}");
            }
        }
    }

    private static void SyncCancel(Define_BattleModeType __0, ref Action<BackgroundBattleCancelResponse> __1)
    {
        Action<BackgroundBattleCancelResponse> notify = __1;
        if (notify == null) return;
        __1 = canceled => CommonPacket.SendBackgroundBattleStatusRequest(__0, (_, rewards) =>
        {
            AddMedals(__0, rewards);
            notify(canceled);
        }, (_, _) => notify(canceled));
    }

    private static void AddMedals(Define_BattleModeType mode, List<ItemBaseInfo> rewards)
    {
        if (mode != Define_BattleModeType.Pvp || rewards.Count == 0) return;
        var contexts = (IDictionary)contextsField.GetValue(null);
        object context = contexts[mode];
        if (context == null) return;
        var data = (BackgroundBattleManager.BattleData)dataField.GetValue(context);
        foreach (ItemBaseInfo reward in rewards)
        {
            if (rewardType(reward) == (int)EElementType.PVPMedal)
                data.TotalMedalCount += reward.Count;
        }
        dataField.SetValue(context, data);
    }
}
