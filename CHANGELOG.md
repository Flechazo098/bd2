# 更新日志

## client 2.40.16+client.0.2.23 · 2026-12-19

> type: update
> url: https://bd2-test.45.76.195.129.sslip.io/releases/stable/bd2client.zip

### en_us: Launcher security and download progress

- Download the full launcher ZIP from the stable link and extract it over the closed launcher. Older versions cannot update automatically across this signing key change.
- Resource downloads now use the size of missing files. If sizes are unavailable, progress follows the number of completed files.

### zh_cn: 启动器安全升级与下载进度修复

- 请关闭启动器，从固定链接下载完整 ZIP，解压覆盖原启动器目录。本次更换签名密钥，旧版无法自动升级。
- 资源下载按缺失文件的总大小显示进度，大小未知时按已完成文件数计算。

### zh_tw: 啟動器安全升級與下載進度修正

- 請關閉啟動器，從固定連結下載完整 ZIP，解壓縮並覆蓋原啟動器目錄。本次更換簽章金鑰，舊版無法自動升級。
- 資源下載依缺少檔案的總大小顯示進度，大小未知時依已完成的檔案數計算。

### ja_jp: ランチャーのセキュリティ更新と進捗表示の修正

- ランチャーを終了し、固定リンクから完全版 ZIP をダウンロードして元のフォルダーに上書き展開してください。署名鍵の変更により旧版からの自動更新はできません。
- 不足しているファイルの合計サイズに基づいて進捗を表示します。サイズが不明な場合は完了したファイル数を使用します。

### ko_kr: 런처 보안 업데이트 및 다운로드 진행률 수정

- 런처를 종료한 뒤 고정 링크에서 전체 ZIP 파일을 내려받아 기존 런처 폴더에 덮어쓰세요. 서명 키 변경으로 이전 버전에서는 자동 업데이트가 불가능합니다.
- 누락된 파일의 총용량을 기준으로 진행률을 표시합니다. 용량을 알 수 없으면 완료한 파일 수를 사용합니다.

## server 2.40.16+server.0.2.8 · 2026-12-19

> type: update
> migration: none

### en_us: Hybrid signature and migration update

- Both signatures are now required for updates and database migrations. Encrypted migration downloads require launcher 0.2.23 or later.

### zh_cn: 更新签名与迁移包升级

- 更新与数据库迁移须同时通过两种签名验证。加密迁移包需要启动器 0.2.23 或更高版本。

### zh_tw: 更新簽章與遷移套件升級

- 更新與資料庫遷移須同時通過兩種簽章驗證。加密遷移套件需要啟動器 0.2.23 或更新版本。

### ja_jp: 更新署名と移行パッケージの更新

- 更新とデータベース移行には両方の署名の検証が必要です。暗号化された移行パッケージにはランチャー 0.2.23 以降が必要です。

### ko_kr: 업데이트 서명 및 마이그레이션 패키지 변경

- 업데이트와 데이터베이스 마이그레이션에는 두 서명 모두의 검증이 필요합니다. 암호화된 마이그레이션 패키지는 런처 0.2.23 이상에서 받을 수 있습니다.

## client 2.40.16+client.0.2.22 · 2026-12-15

> type: update

### en_us: Launcher updates and localized news

- Fixed repeated server checks that left the launcher showing “Installing update” after updates finished. The status panel now shows the current step and where a failure occurred.
- Interrupted launcher and plugin downloads can resume. The launcher verifies each file before installation.
- News headlines and article links now follow the selected language.

### zh_cn: 启动器更新与多语言新闻

- 修复更新完成后反复检查服务器、一直显示“正在安装更新”的问题。更新区会显示当前步骤和失败步骤。
- 启动器与插件下载中断后可断点续传，安装前会校验完整文件。
- 新闻标题和文章链接会随启动器语言切换。

### zh_tw: 啟動器更新與多語言新聞

- 修正更新完成後反覆檢查伺服器、持續顯示「正在安裝更新」的問題。更新區會顯示目前步驟與失敗步驟。
- 啟動器與外掛下載中斷後可接續下載，安裝前會驗證完整檔案。
- 新聞標題與文章連結會隨啟動器語言切換。

### ja_jp: ランチャーの更新と多言語ニュース

- 更新後もサーバーの確認が繰り返され、インストール中の表示が消えない問題を修正しました。現在の処理と失敗した手順を確認できます。
- ランチャーとプラグインのダウンロードを中断した位置から再開できます。インストール前にファイル全体を検証します。
- ニュースの見出しと記事のリンクがランチャーの表示言語に合わせて切り替わります。

### ko_kr: 런처 업데이트 및 다국어 뉴스

- 업데이트가 끝난 뒤에도 서버 확인이 반복되어 설치 중 표시가 사라지지 않던 문제를 수정했습니다. 현재 진행 단계와 실패한 단계를 확인할 수 있습니다.
- 런처와 플러그인 다운로드가 중단되면 이어받을 수 있습니다. 설치 전에 파일 전체를 검증합니다.
- 런처에서 선택한 언어에 따라 뉴스 제목과 기사 링크가 바뀝니다.

## client 2.40.16+client.0.2.21 · 2026-12-12

> type: update

### en_us: Fix launching after switching servers

- The launcher now recognizes migrations already applied to the local save when you switch server addresses. Matching patches are applied only once, so switching servers no longer blocks the game from starting.

### zh_cn: 修复切换服务器后无法启动

- 启动器会识别本地存档已应用的补丁。切换服务器地址时，同一份补丁只执行一次，已有存档可正常启动。

### zh_tw: 修正切換伺服器後無法啟動

- 啟動器會辨識本機存檔已套用的修補。切換伺服器位址時，相同修補只會執行一次，既有存檔可正常啟動。

### ja_jp: サーバー切り替え後の起動を修正

- サーバーのアドレスを切り替えても、ランチャーがローカルセーブに適用済みの修正を認識します。同じ修正は一度だけ適用され、既存のセーブデータで起動できます。

### ko_kr: 서버 변경 후 실행 문제 수정

- 서버 주소를 변경해도 런처가 로컬 저장 데이터에 이미 적용된 패치를 인식합니다. 같은 패치는 한 번만 적용되므로 기존 저장 데이터로 게임을 실행할 수 있습니다.

## client 2.40.16+client.0.2.20 · 2026-12-10

> type: update

### en_us: New launcher and background battles

- Update the game and plugins for 2.40.16, with a redesigned launcher and an integrated news panel.
- Start background battles from the auto-battle settings in Mirror War and Golden Colosseum. Progress resumes after signing in again, and cancellation synchronizes tickets and rewards from completed battles.

### zh_cn: 新版启动器与后台战斗

- 游戏客户端和插件适配 2.40.16，启用新版启动器界面，并在启动器内展示更新公告。
- 镜中之战和黄金竞技场可在自动战斗设置中开启后台战斗。重新登录可查看进度，取消时会同步已完成场次的票券与奖励。

### zh_tw: 新版啟動器與背景戰鬥

- 遊戲用戶端與插件支援 2.40.16，啟用新版啟動器介面，並在啟動器內顯示更新公告。
- 鏡中之戰與黃金競技場可在自動戰鬥設定中開啟背景戰鬥。重新登入可查看進度，取消時會同步已完成場次的票券與獎勵。

### ja_jp: 新しいランチャーとバックグラウンド戦闘

- ゲームクライアントとプラグインが 2.40.16 に対応しました。ランチャーの画面を刷新し、お知らせを表示します。
- 鏡戦争と黄金の闘技場では自動戦闘設定からバックグラウンド戦闘を開始できます。再ログイン後も進行状況を確認でき、キャンセル時には完了した戦闘のチケットと報酬が反映されます。

### ko_kr: 새 런처와 백그라운드 전투

- 게임 클라이언트와 플러그인이 2.40.16을 지원합니다. 새 런처 화면에서 업데이트 공지를 확인할 수 있습니다.
- 거울전쟁과 황금 투기장의 자동 전투 설정에서 백그라운드 전투를 시작할 수 있습니다. 다시 로그인하면 진행 상황을 확인할 수 있으며, 취소하면 완료된 전투의 티켓과 보상이 반영됩니다.

## server 2.40.16+server.0.2.7 · 2026-12-10

> type: update
> migration: irreversible
> backup: yes

### en_us: Background PvP and 2.40.16 gameplay

- Update GameData and event schedules for 2.40.16. Back up and migrate 2.38.11 player saves before starting the new server.
- Run Mirror War and Golden Colosseum background battles on the server. Queued battles survive a restart, and completed battles record ticket use, ratings and rewards. Background records show the result and formations.
- Support guaranteed costume draws for a selected element, selectable equipment draws, daily challenge progress and multi-slot hunt dispatch.
- Update farm action battles and support delivery for selectable shop packages.

### zh_cn: 后台竞技场与 2.40.16 玩法适配

- 更新 2.40.16 的 GameData 和活动排期。启动新版服务前须备份并迁移 2.38.11 玩家存档。
- 支持镜中之战和黄金竞技场后台战斗。任务在服务端重启后可续跑，逐场结算票券、积分与奖励，战绩可查看结果和阵容。
- 支持属性必得服装抽取、装备自选抽取、每日挑战进度及多槽位狩猎派遣。
- 更新农场动作战斗，支持商店自选礼包发放。

### zh_tw: 背景競技場與 2.40.16 玩法支援

- 更新 2.40.16 的 GameData 和活動排程。啟動新版伺服器前須備份並遷移 2.38.11 玩家存檔。
- 支援鏡中之戰和黃金競技場背景戰鬥。伺服器重啟後可繼續任務，逐場結算票券、積分及獎勵，戰績可查看結果和陣容。
- 支援指定屬性必得服裝抽取、自選裝備抽取、每日挑戰進度及多欄位狩獵派遣。
- 更新農場動作戰鬥，支援商店自選禮包發放。

### ja_jp: バックグラウンド PvP と 2.40.16 への対応

- 2.40.16 のゲームデータとイベント日程に更新しました。新しいサーバーを起動する前に、2.38.11 のプレイヤーデータをバックアップして移行してください。
- 鏡戦争と黄金の闘技場のバックグラウンド戦闘に対応しました。サーバーの再起動後も続行でき、戦闘ごとにチケット、ポイント、報酬が反映されます。履歴では結果と編成を確認できます。
- 属性指定のコスチューム確定ガチャ、装備選択ガチャ、デイリーチャレンジの進捗、複数枠の狩猟派遣に対応しました。
- 農場のアクションバトルを更新し、ショップの選択式パックの配布に対応しました。

### ko_kr: 백그라운드 PvP 및 2.40.16 콘텐츠

- 2.40.16의 게임 데이터와 이벤트 일정을 갱신했습니다. 새 서버를 시작하기 전에 2.38.11 플레이어 저장 데이터를 백업하고 이전해야 합니다.
- 거울전쟁과 황금 투기장의 백그라운드 전투를 지원합니다. 서버 재시작 후에도 이어지며, 완료한 전투마다 티켓, 점수와 보상이 반영됩니다. 전투 기록에서 결과와 편성을 확인할 수 있습니다.
- 속성 선택 코스튬 확정 뽑기, 장비 선택 뽑기, 일일 도전 진행도와 여러 슬롯의 사냥 파견을 지원합니다.
- 농장 액션 전투를 갱신하고 상점의 선택형 패키지 지급을 지원합니다.

## client 2.38.11+client.0.2.19 · 2026-11-12

> type: update

### en_us: Version 2.38.11 and farm editing improvements

- Update the game client and resources to 2.38.11.
- Add rotation and removal for multiple selected objects in the farm editor, including removing editable buildings below their usual minimum count.
- Gather friend online indicators, pass reward popups, My Room wallpaper fixes, commission navigation fixes, startup window preferences and performance overlay controls in BetterExperience. Each module can be enabled or disabled separately.
- Refresh extracted sound banks when the game resources or sound quality change, fixing stale audio after updates.
- Keep inventory and storage capacity checks aligned with the server's item stack rules, including unlimited stacks, and refresh changed stacks correctly.

### zh_cn: 2.38.11 更新与农场编辑优化

- 游戏客户端和资源更新至 2.38.11。
- 农场编辑器支持对多选物件整体旋转和批量移除，并可移除原本受最低保留数量限制的可编辑建筑。
- 好友在线标记、通行证领奖弹窗、小屋墙纸修复、委托导航修复、启动窗口偏好和性能浮层控制统一归入 BetterExperience，各模块可独立开关。
- 游戏资源或音质设置变化后刷新已提取的音频库，修复更新后沿用旧音频缓存的问题。
- 背包和仓库容量判断与服务器的物品堆叠规则同步，支持无限堆叠，并正确刷新发生变化的堆叠。

### zh_tw: 2.38.11 更新與農場編輯改善

- 遊戲用戶端與資源更新至 2.38.11。
- 農場編輯器支援整體旋轉及批次移除多選物件，並可移除原本受最低保留數量限制的可編輯建築。
- 好友上線標記、通行證領獎視窗、小屋牆紙修正、委託導航修正、啟動視窗偏好及效能浮層控制統一移至 BetterExperience，各模組可獨立開關。
- 遊戲資源或音質設定變更後更新已擷取的音效資料，修正更新後仍使用舊音效快取的問題。
- 背包及倉庫容量判斷與伺服器的物品堆疊規則同步，支援無限堆疊，並正確更新發生變化的堆疊。

### ja_jp: 2.38.11対応と農場編集の改善

- ゲームクライアントとリソースを2.38.11に更新しました。
- 農場エディターで複数選択したオブジェクトの一括回転と撤去に対応しました。編集可能な建物は通常の最低設置数を下回って撤去できます。
- フレンドのオンライン表示、パス報酬のポップアップ、マイルームの壁紙修正、依頼のナビゲーション修正、起動時のウィンドウ設定、パフォーマンス表示の制御をBetterExperienceにまとめました。各機能を個別に切り替えられます。
- リソースや音質設定の変更時に展開済みのサウンドデータを更新し、アップデート後も古い音声キャッシュが使われる問題を修正しました。
- インベントリと倉庫の容量判定をサーバーのスタック設定に合わせ、無制限スタックとスタック変更後の表示更新に対応しました。

### ko_kr: 2.38.11 업데이트 및 농장 편집 개선

- 게임 클라이언트와 리소스를 2.38.11로 업데이트했습니다.
- 농장 편집기에서 여러 오브젝트를 선택해 함께 회전하거나 일괄 제거할 수 있습니다. 편집 가능한 건물은 기본 최소 배치 수 아래로도 제거할 수 있습니다.
- 친구 온라인 표시, 패스 보상 팝업, 마이룸 벽지 수정, 의뢰 길 안내 수정, 시작 시 창 모드 설정과 성능 표시 제어를 BetterExperience로 모았습니다. 각 모듈을 개별적으로 켜고 끌 수 있습니다.
- 게임 리소스나 음질 설정이 바뀌면 추출된 사운드 데이터를 갱신하여 업데이트 후에도 오래된 오디오 캐시가 사용되던 문제를 수정했습니다.
- 인벤토리와 창고의 용량 판정을 서버의 아이템 중첩 규칙과 동기화하고 무제한 중첩 및 변경된 중첩의 표시 갱신을 지원합니다.

## server 2.38.11+server.0.2.6 · 2026-11-12

> type: update
> migration: irreversible
> backup: yes

### en_us: Element draws, battle sharing and gameplay fixes

- Update game content, event schedules and gameplay rules for 2.38.11. Back up and migrate 2.37.13 saves before starting this version; reverting only the server program cannot roll back an upgraded save.
- Support element-selected draws using the required tickets, with rewards restricted to the selected element. Retrying the same draw preserves its result and avoids repeated payment.
- Save shop favorites to the account and import favorites previously stored by the client.
- Add separate attack and defense presets for Mirror War, including slot expansion, names, icons and skill settings. Support Golden Colosseum's direct opponent matching and its season's first-turn rules.
- Preserve turn counts across multi-phase battles, fixing disconnects when entering the next boss phase.
- Create, look up and delete battle record sharing codes, retaining a history of up to ten codes. Correct costume burst levels and potentials in previously saved battle records.
- Restore missing permanent content unlock tickets from earned progression and reward records, covering story packs, avatar onboarding, cafeteria introductions and fishing trap unlocks. Check timed tickets against their expiration.
- Correct event and guide mission completion totals, including progress restored from rewards already claimed. Send expired daily and weekly mission compensation mail in the player's game language.
- Correct fishing trap timers and settlement. Boat upgrades collect the current catch, honor auto-sell and apply fishing experience; selling fish also updates the fish inventory correctly.
- Support removing editable farm buildings below their minimum count with BetterExperience, and keep inventory stack limits consistent with each account's rules.
- Add a collaboration avatar gift with matching outfit pieces, skipping characters and pieces already owned when claimed.

### zh_cn: 属性抽取、战斗分享与玩法修复

- 游戏内容、活动日程和玩法规则更新至 2.38.11。启动前须备份并迁移 2.37.13 存档；存档升级后，仅回退服务端程序无法恢复旧版本。
- 支持使用指定门票进行属性选择抽取，奖励限定为所选属性；相同抽取请求重试时保留原结果，避免重复扣券。
- 商店收藏随账号保存，并导入旧客户端本地保存的收藏。
- 镜中之战新增独立的进攻、防守预设，支持扩展栏位、名称、图标和技能设置；黄金竞技场支持直接匹配对手，并正确遵循赛季先后手规则。
- 多阶段战斗切换时正确保留回合数，修复进入 Boss 下一阶段时断开连接的问题。
- 支持创建、查询和删除战斗记录分享码，保留最多十条分享码历史；修正旧战斗记录中的服装爆发等级与潜能显示。
- 依据已达成进度和已领取奖励记录恢复缺失的永久玩法解锁凭证，涵盖剧情卡带、虚拟形象初始选择、餐厅介绍和鱼篓解锁；限时凭证按有效期校验。
- 修正活动及引导任务的完成数量统计，已领取奖励对应的进度也能恢复；日常、周常任务到期补发邮件按玩家游戏语言发送。
- 修正鱼篓计时和结算；升级钓鱼船时结算当前渔获，遵循自动出售选项并发放钓鱼经验，出售鱼类后正确更新鱼类背包。
- 配合 BetterExperience 支持移除低于最低保留数量的可编辑农场建筑，并保持物品堆叠上限与账号规则一致。
- 新增联动虚拟形象及配套服饰赠礼，领取时跳过已拥有的角色和部件。

### zh_tw: 屬性抽取、戰鬥分享與玩法修正

- 遊戲內容、活動日程及玩法規則更新至 2.38.11。啟動前須備份並遷移 2.37.13 存檔；存檔升級後，僅退回伺服器程式無法還原舊版本。
- 支援使用指定票券進行屬性選擇抽取，獎勵限定為所選屬性；重試相同抽取請求時保留原結果，避免重複扣券。
- 商店收藏隨帳號儲存，並匯入舊用戶端保存在本機的收藏。
- 鏡中之戰新增獨立的進攻、防守預設，支援擴充欄位、名稱、圖示及技能設定；黃金競技場支援直接配對對手，並正確遵循賽季先後手規則。
- 多階段戰鬥切換時正確保留回合數，修正進入 Boss 下一階段時斷線的問題。
- 支援建立、查詢及刪除戰鬥記錄分享碼，保留最多十筆分享碼歷史；修正舊戰鬥記錄中的服裝爆發等級及潛能顯示。
- 依據已達成進度與已領取獎勵記錄，恢復遺失的永久玩法解鎖憑證，涵蓋劇情卡帶、虛擬形象初始選擇、餐廳介紹及魚簍解鎖；限時憑證依有效期限驗證。
- 修正活動及引導任務的完成數量統計，也能恢復已領獎對應的進度；日常、週常任務到期補發郵件依玩家遊戲語言寄送。
- 修正魚簍計時及結算；升級釣魚船時結算目前漁獲，遵循自動出售選項並發放釣魚經驗，出售魚類後正確更新魚類背包。
- 配合 BetterExperience 支援移除低於最低保留數量的可編輯農場建築，並維持物品堆疊上限與帳號規則一致。
- 新增聯動虛擬形象及配套服飾贈禮，領取時略過已擁有的角色及部件。

### ja_jp: 属性選択ガチャ、戦闘共有と不具合修正

- ゲームコンテンツ、イベント日程、各種ルールを2.38.11に更新しました。起動前に2.37.13のセーブデータをバックアップして移行してください。移行後はサーバープログラムだけを戻しても旧バージョンには戻せません。
- 専用チケットを使う属性選択ガチャに対応し、選択した属性の報酬を抽選します。同じ抽選の再送時は結果を保持し、チケットの重複消費を防ぎます。
- ショップのお気に入りをアカウントに保存し、旧クライアントのローカル設定を取り込みます。
- 鏡戦争に攻撃用と防御用の独立したプリセットを追加し、枠の拡張、名前、アイコン、スキル設定に対応しました。黄金の闘技場の直接マッチングと、シーズンごとの先攻・後攻ルールに対応しました。
- 複数段階の戦闘でターン数を維持し、ボスの次段階に移る際に切断される問題を修正しました。
- 戦闘記録の共有コードの作成、検索、削除に対応し、最大10件のコード履歴を保持します。以前の戦闘記録でコスチュームのバーストレベルと潜在能力が入れ替わる問題を修正しました。
- 達成済みの進行や受取済みの報酬を基に、不足した永続コンテンツ解放チケットを復元します。ストーリーパック、アバターの初回選択、食堂の紹介、魚かごの解放に対応し、期限付きチケットの有効期限も確認します。
- イベントとガイドミッションの完了数を修正し、受取済み報酬からも進捗を復元します。期限切れの日次・週次ミッションの補填メールをプレイヤーのゲーム言語で送ります。
- 魚かごのタイマーと受取処理を修正しました。釣り船の強化時に現在の漁獲を回収し、自動売却設定と釣り経験値を反映します。魚の売却後も所持一覧を正しく更新します。
- BetterExperienceと組み合わせて、編集可能な農場建物を最低設置数未満まで撤去できます。アイテムのスタック上限もアカウントの設定に合わせます。
- コラボアバターと対応する衣装パーツのプレゼントを追加しました。受取時に所持済みのキャラクターとパーツを除外します。

### ko_kr: 속성 선택 뽑기, 전투 공유 및 플레이 수정

- 게임 콘텐츠, 이벤트 일정과 플레이 규칙을 2.38.11로 업데이트했습니다. 실행 전에 2.37.13 저장 데이터를 백업하고 이전해야 합니다. 저장 데이터 업그레이드 후에는 서버 프로그램만 되돌려 이전 버전으로 복구할 수 없습니다.
- 지정된 티켓을 사용하는 속성 선택 뽑기를 지원하며 선택한 속성의 보상만 추첨합니다. 동일한 뽑기 요청을 재시도하면 기존 결과를 유지하고 티켓 중복 소모를 방지합니다.
- 상점 즐겨찾기를 계정에 저장하고 이전 클라이언트의 로컬 즐겨찾기를 가져옵니다.
- 거울전쟁에 공격용과 방어용 프리셋을 따로 추가하고 슬롯 확장, 이름, 아이콘과 스킬 설정을 지원합니다. 황금 투기장의 직접 상대 매칭과 시즌별 선후공 규칙을 지원합니다.
- 다단계 전투에서 턴 수를 유지하여 보스의 다음 단계로 넘어갈 때 연결이 끊기던 문제를 수정했습니다.
- 전투 기록 공유 코드 생성, 조회와 삭제를 지원하고 최대 10개의 코드 이력을 보관합니다. 이전 전투 기록의 코스튬 버스트 레벨 및 잠재력 표시를 수정했습니다.
- 달성한 진행도와 수령한 보상 기록을 바탕으로 누락된 영구 콘텐츠 해금 티켓을 복구합니다. 스토리팩, 아바타 최초 선택, 식당 소개와 통발 해금에 적용하며 기간제 티켓의 만료 여부도 확인합니다.
- 이벤트 및 가이드 미션 완료 수를 수정하고 이미 받은 보상에 해당하는 진행도도 복구합니다. 일일·주간 미션 만료 보상 우편을 플레이어의 게임 언어로 보냅니다.
- 통발 타이머와 정산을 수정했습니다. 낚싯배를 강화하면 현재 어획물을 수령하며 자동 판매 설정과 낚시 경험치를 반영합니다. 물고기 판매 후 보유 목록도 올바르게 갱신합니다.
- BetterExperience와 함께 편집 가능한 농장 건물을 최소 배치 수 아래로 제거할 수 있습니다. 아이템 중첩 한도도 계정별 규칙에 맞게 유지합니다.
- 콜라보 아바타 및 전용 의상 부위 선물을 추가했습니다. 수령 시 이미 보유한 캐릭터와 부위는 제외합니다.

## client 2.37.13+client.0.2.18 · 2026-10-26

> type: update

### en_us: Preset battle actions with supporters and arena teams

- Keep ordinary preset first-turn actions working when the party includes a borrowed supporter; supporters continue using their own actions and are excluded from preset member matching.
- Exclude Golden Colosseum battles from ordinary preset action overrides, keeping each mode’s own team and action settings separate.

### zh_cn: 助战与竞技场预设动作修复

- 普通队伍带借用助战时仍可正确匹配预设并应用首轮动作；助战独立行动，不参与普通预设成员匹配。
- 黄金竞技场不再误用普通预设的首轮动作，保留各玩法自己的配队和行动设置。

### zh_tw: 助戰與競技場預設動作修正

- 普通隊伍包含借用助戰時，仍能正確比對預設並套用首輪動作；助戰獨立行動，不參與普通預設成員比對。
- 黃金競技場不再誤用普通預設的首輪動作，保留各玩法自己的配隊及行動設定。

### ja_jp: 助っ人と闘技場のプリセット動作修正

- 通常編成に借用した助っ人がいてもプリセットを正しく照合し、初手の行動を適用します。助っ人は照合対象から除外し、独自の行動を維持します。
- 黄金の闘技場では通常プリセットの初手設定を適用せず、各モードの編成と行動設定を維持します。

### ko_kr: 지원 캐릭터 및 투기장 프리셋 행동 수정

- 일반 편성에 빌린 지원 캐릭터가 있어도 프리셋을 올바르게 확인하고 첫 턴 행동을 적용합니다. 지원 캐릭터는 프리셋 구성원 비교에서 제외하고 자체 행동을 유지합니다.
- 황금 투기장에 일반 프리셋의 첫 턴 설정이 잘못 적용되지 않도록 하여 각 모드의 편성 및 행동 설정을 유지합니다.

## server 2.37.13+server.0.2.5 · 2026-10-26

> type: update
> migration: none

### en_us: Party presets and airship talents

- Share formation validation across ordinary parties, PvP, guild raids and Fiend Hunts while retaining each mode’s capacity and grid rules. Fix guild raid saves rejecting the seventh action slot and the last cells of the 5×5 grid, and reject duplicate action orders in Fiend Hunt teams.
- Preserve parties when saving only action settings in guild raids and Fiend Hunts. Merge settings by character, battle mode and monster so changes do not erase other saved actions.
- Resolve the airship lobby before its first position save, keeping dungeon and lobby maps correct when entering stages, returning or reconnecting. Fix valid talent requests being rejected because the current map was unknown.

### zh_cn: 配队预设与飞船天赋修复

- 普通配队、PvP、公会联合战和魔兽追踪共用编队校验，各玩法保留独立的人数与棋盘规则；修复公会第七行动位、5×5 棋盘后部位置无法保存的问题，并补上魔兽同队行动序号去重。
- 修复公会与魔兽仅保存技能设置时清空配队的问题；技能设置按角色、战斗模式和怪物分别合并，保留其他已保存设置。
- 补齐首次保存位置前的飞船大厅地图识别，进入关卡、返回大厅和重连时保持正确场景，修复合法天赋请求因地图未知而被拒绝的问题。

### zh_tw: 配隊預設與飛船天賦修正

- 普通配隊、PvP、公會聯合戰與魔獸追蹤共用編隊驗證，各玩法保留獨立的人數及棋盤規則；修正公會第七行動位、5×5 棋盤後段位置無法儲存的問題，並補上魔獸同隊行動順序去重。
- 修正公會與魔獸僅儲存技能設定時清空配隊的問題；技能設定依角色、戰鬥模式及怪物合併，保留其他已儲存設定。
- 補齊首次儲存位置前的飛船大廳地圖識別，進入關卡、返回大廳及重新連線時維持正確場景，修正合法天賦請求因地圖未知而遭拒絕的問題。

### ja_jp: 編成プリセットと飛行船の才能スキル修正

- 通常編成、PvP、ギルドレイド、魔獣追跡の編成検証を共通化し、各モードの人数と盤面ルールを維持しました。ギルドの7番目の行動順と5×5盤面の後方マスを保存できない問題を修正し、魔獣の同一チーム内の行動順重複を検出します。
- ギルドと魔獣でスキル設定だけを保存すると編成が消える問題を修正しました。設定はキャラクター、戦闘モード、モンスターごとに更新し、他の設定を保持します。
- 最初の位置保存前でも飛行船ロビーを識別し、ステージ進入、ロビーへの帰還、再接続時のマップを正しく扱います。現在地不明で有効な才能スキルが拒否される問題を修正しました。

### ko_kr: 편성 프리셋 및 비행선 재능 수정

- 일반 편성, PvP, 길드 레이드와 마수 추적의 편성 검증을 공통화하고 각 모드의 인원 및 전장 규칙을 유지했습니다. 길드의 일곱 번째 행동 순서와 5×5 전장 뒤쪽 칸을 저장하지 못하는 문제를 수정하고 마수 팀 내 행동 순서 중복을 검사합니다.
- 길드와 마수에서 스킬 설정만 저장할 때 편성이 지워지던 문제를 수정했습니다. 캐릭터, 전투 모드와 몬스터별로 설정을 병합하여 다른 설정을 보존합니다.
- 첫 위치 저장 전에도 비행선 로비를 식별하고 스테이지 진입, 로비 복귀 및 재접속 시 올바른 맵을 유지합니다. 현재 맵을 알 수 없어 유효한 재능 요청이 거부되던 문제를 수정했습니다.

## client 2.37.13+client.0.2.17 · 2026-10-25

> type: update

### en_us: AI translation settings and PvP battle reports

- Keep the main chat’s translation switch and AI configuration entry in Chat Settings, removing duplicate controls from the chat bar. Open AI settings above the window that launched it so its controls remain accessible.
- Add PvP battle reports with remaining team health, survivors and turn count for matchmaking analysis. Existing battle results continue to work when no report is available.

### zh_cn: AI 翻译设置与 PvP 战斗统计

- 主聊天的自动翻译开关和 AI 设置统一保留在聊天设置中，移除聊天栏的重复入口；AI 设置面板显示在打开它的窗口上方，避免被遮挡而无法操作。
- 补充 PvP 双方剩余生命、存活人数和回合数统计，为匹配分析提供数据；无法取得统计时仍正常提交原有战斗结果。

### zh_tw: AI 翻譯設定與 PvP 戰鬥統計

- 主聊天的自動翻譯開關與 AI 設定統一保留在聊天設定中，移除聊天列的重複入口；AI 設定面板顯示於開啟它的視窗上方，避免遭遮擋而無法操作。
- 補充 PvP 雙方剩餘生命、存活人數與回合數統計，提供配對分析資料；無法取得統計時仍正常提交原有戰鬥結果。

### ja_jp: AI翻訳設定とPvP戦闘統計

- メインチャットの自動翻訳スイッチとAI設定をチャット設定にまとめ、チャットバーの重複した入口を削除しました。AI設定は呼び出し元のウィンドウより手前に表示し、操作できるようにしました。
- PvPの両チームの残りHP、生存人数、ターン数をマッチング分析用に報告します。統計を取得できなくても通常の戦闘結果は送信します。

### ko_kr: AI 번역 설정 및 PvP 전투 통계

- 메인 채팅의 자동 번역 스위치와 AI 설정을 채팅 설정에 모으고 채팅 바의 중복 진입 버튼을 제거했습니다. AI 설정 창을 호출한 창보다 앞에 표시하여 가려지지 않고 조작할 수 있습니다.
- PvP 양 팀의 남은 체력, 생존 인원과 턴 수를 매칭 분석에 보고합니다. 통계를 얻지 못하더라도 기존 전투 결과는 정상 전송합니다.

## server 2.37.13+server.0.2.4 · 2026-10-25

> type: update
> migration: none

### en_us: PvP matchmaking and gameplay fixes

- Choose Mirror War and Golden Colosseum opponents using skill ratings and a learned win-probability model that accounts for available team power, account experience, team size and turn order. Matchmaking ratings persist across seasons; existing season scores and rewards keep their rules.
- When no opponent is available, show the game’s native message and end matching without retrying until a network timeout or consuming a challenge ticket.
- Keep active sessions alive during long battles so retrying a tower battle does not reconnect after an idle timeout.
- Accept native negative furniture rotation and interaction values when saving My Room layouts and presets.
- Initialize multiplayer fishing ticket recharge information when logging in, fixing the missing-schedule exception when opening fishing.

### zh_cn: PvP 匹配优化与玩法修复

- 镜中之战和黄金竞技场按隐藏实力评分与学习得到的胜率选择对手，结合可用的队伍战力、账号经验、队伍人数和先后手信息。匹配评分跨赛季保留，赛季积分和奖励仍遵循原有规则。
- 没有可匹配对手时使用游戏原生提示并结束匹配，不再重试到网络超时，也不消耗挑战门票。
- 长时间战斗期间正确维持活跃会话，修复塔内重来因闲置超时而重连的问题。
- 修复小屋布局和预设保存错误拒绝家具负数朝向、互动状态而断联的问题。
- 补齐登录时的多人钓鱼门票充能信息，修复打开钓鱼界面时缺少计时记录的异常。

### zh_tw: PvP 配對最佳化與玩法修正

- 鏡中之戰與黃金競技場依隱藏實力評分及學習得到的勝率選擇對手，結合可用的隊伍戰力、帳號經驗、隊伍人數與先後手資訊。配對評分跨賽季保留，賽季積分與獎勵仍遵循原有規則。
- 沒有可配對對手時顯示遊戲原生提示並結束配對，不再重試至網路逾時，也不消耗挑戰門票。
- 長時間戰鬥期間正確維持活躍連線，修正塔內重試因閒置逾時而重新連線的問題。
- 修正儲存小屋配置與預設時，錯誤拒絕家具負數朝向及互動狀態而斷線的問題。
- 補齊登入時的多人釣魚門票充能資訊，修正開啟釣魚介面時缺少計時記錄的異常。

### ja_jp: PvPマッチングの改善と不具合修正

- 鏡戦争と黄金の闘技場で、内部レーティングと学習した勝率を使って対戦相手を選択します。取得できる編成戦闘力、アカウント経験値、人数、先攻・後攻を考慮します。レーティングはシーズンをまたいで保持し、シーズン得点と報酬のルールは維持します。
- 対戦相手がいない場合はゲーム標準のメッセージを表示してマッチングを終了します。通信タイムアウトまで再試行せず、挑戦チケットも消費しません。
- 長時間の戦闘中もセッションを維持し、塔で再挑戦すると待機タイムアウトにより再接続する問題を修正しました。
- マイルームの配置やプリセット保存時に、家具の負数の向き・インタラクション値が拒否されて切断する問題を修正しました。
- ログイン時にマルチ釣りチケットの回復情報を初期化し、釣り画面を開くとスケジュール情報不足で例外が発生する問題を修正しました。

### ko_kr: PvP 매칭 개선 및 플레이 오류 수정

- 거울전쟁과 황금 투기장은 숨겨진 실력 평점과 학습된 승률로 상대를 선택하며, 사용 가능한 편성 전투력, 계정 경험치, 팀 인원과 선후공 정보를 반영합니다. 평점은 시즌이 바뀌어도 유지되고 시즌 점수와 보상 규칙은 그대로 적용됩니다.
- 매칭할 상대가 없으면 게임 기본 안내를 표시하고 매칭을 종료합니다. 네트워크 시간 초과까지 재시도하거나 도전권을 소모하지 않습니다.
- 장시간 전투 중에도 세션을 유지하여 탑에서 재도전할 때 유휴 시간 초과로 재접속되던 문제를 수정했습니다.
- 마이룸 배치와 프리셋 저장 시 가구의 음수 방향 및 상호작용 값이 잘못 거부되어 연결이 끊기는 문제를 수정했습니다.
- 로그인 시 멀티 낚시 도전권 충전 정보를 초기화하여 낚시 화면을 열 때 시간표 정보 누락으로 예외가 발생하는 문제를 수정했습니다.

## client 2.37.13+client.0.2.16 · 2026-10-25

> type: update

### en_us: Preset first-turn actions and client update fixes

- Configure each character's first-turn normal attack, knock-back or costume skill and burst level in the team preset's action editor. Choices are saved with the preset and restored after reconnecting; later turns follow the game's normal behavior.
- Fix a crash when placing the first wallpaper on an empty wall in My Room.
- Fix incorrect client-update prompts caused by missing plugin version reports. Report actual loaded managed plugins while keeping third-party plugins separate, and allow future plugin additions without blocking launcher updates.
- Fix development launches being rejected when release identifiers differ despite compatible versions and identical game resources.

### zh_cn: 预设首轮出手与客户端更新修复

- 在配队预设的“出手方式”中，为每名角色选择首轮普攻、击退或服装技能及爆发等级。配置随预设保存，重连后恢复，后续回合交给游戏处理。
- 修复小屋空墙面首次放置墙纸时崩溃的问题。
- 修复漏报插件版本导致的“需要更新客户端”误提示，按实际加载结果识别受管理插件，不混入第三方插件；后续新增插件也不会阻断启动器更新。
- 修复开发模式下版本和游戏资源均兼容，却因发布标识不同而无法启动的问题。

### zh_tw: 預設首輪行動與用戶端更新修正

- 在配隊預設的「出手方式」中，為每名角色選擇首輪普攻、擊退或服裝技能與爆發等級。設定隨預設儲存，重新連線後恢復，後續回合交給遊戲處理。
- 修正小屋空牆面首次放置壁紙時崩潰的問題。
- 修正漏報插件版本導致的「需要更新用戶端」誤提示，依實際載入結果識別受管理插件，不混入第三方插件；後續新增插件也不會阻擋啟動器更新。
- 修正開發模式下版本與遊戲資源均相容，卻因發布識別碼不同而無法啟動的問題。

### ja_jp: プリセットの初回行動とクライアント更新の修正

- 編成プリセットの行動エディターで、各キャラクターの初回の通常攻撃、ノックバック、コスチュームスキルとバーストレベルを選べます。設定はプリセットとともに保存され、再接続後も復元されます。以降のターンは通常のゲーム動作に従います。
- マイルームの空の壁に初めて壁紙を配置するとクラッシュする問題を修正しました。
- プラグインのバージョン報告漏れによる誤った更新要求を修正しました。管理対象のプラグインは実際の読み込み状態から判定し、第三者製プラグインは含めません。今後のプラグイン追加でもランチャーの更新を妨げません。
- 開発モードで、バージョンとゲームリソースが互換でもリリース識別子の違いにより起動できない問題を修正しました。

### ko_kr: 프리셋 첫 턴 행동 및 클라이언트 업데이트 수정

- 편성 프리셋의 행동 편집기에서 캐릭터별 첫 턴의 일반 공격, 넉백 또는 코스튬 스킬과 버스트 단계를 선택할 수 있습니다. 설정은 프리셋과 함께 저장되고 재접속 후 복원되며, 이후 턴은 게임의 기본 동작을 따릅니다.
- 마이룸의 빈 벽에 처음 벽지를 배치할 때 발생하는 충돌을 수정했습니다.
- 플러그인 버전 보고 누락으로 잘못 표시되던 업데이트 요구를 수정했습니다. 관리 대상 플러그인은 실제 로드 상태로 확인하고 타사 플러그인은 포함하지 않습니다. 이후 새 플러그인이 추가되어도 런처 업데이트를 차단하지 않습니다.
- 개발 모드에서 버전과 게임 리소스가 호환되어도 릴리스 식별자가 다르면 실행할 수 없던 문제를 수정했습니다.

## server 2.37.13+server.0.2.3 · 2026-10-25

> type: update
> migration: none

### en_us: Preserve health when changing equipment

- Equipping, removing or upgrading gear and switching presets now preserve the character's health percentage. Full health stays full, injured characters retain their health ratio, and defeated characters remain defeated.
- Transferring equipped gear updates both characters' health together with the equipment change.

### zh_cn: 换装与切换预设保留生命比例

- 穿戴、卸下、强化装备或切换预设时，当前生命按新生命上限同比换算：满血保持满血，受伤保留比例，阵亡角色不会复活。
- 转移已穿戴装备时，装备原持有者与接收者的生命会随装备一同保存。

### zh_tw: 換裝與切換預設保留生命比例

- 穿戴、卸下、強化裝備或切換預設時，目前生命會依新生命上限同比換算：滿血維持滿血，受傷保留比例，陣亡角色不會復活。
- 轉移已穿戴裝備時，裝備原持有者與接收者的生命會隨裝備一同儲存。

### ja_jp: 装備変更時のHP割合を保持

- 装備の着脱・強化やプリセットの切り替え時に、変更後の最大HPに合わせて現在HPの割合を維持します。満タンなら満タンを維持し、戦闘不能のキャラクターは復活しません。
- 装備を他のキャラクターへ移す際、両者のHPを装備変更と同時に保存します。

### ko_kr: 장비 변경 시 체력 비율 유지

- 장비 착용, 해제, 강화 및 프리셋 변경 시 새로운 최대 체력에 맞춰 현재 체력 비율을 유지합니다. 최대 체력은 그대로 유지되고, 부상 비율도 유지되며, 전투 불능 캐릭터는 부활하지 않습니다.
- 착용한 장비를 옮기면 기존 착용자와 새 착용자의 체력을 장비 변경과 함께 저장합니다.

## client 2.37.13+client.0.2.13 · 2026-10-25

> type: update

### en_us: Fix health display after switching presets

- Prevent intermediate equipment changes while applying a preset from reducing a full-health character's HP. After all slots are applied, retain the server's final health value and refresh the display.

### zh_cn: 修复切换预设后的生命显示

- 修复应用预设时逐件替换装备导致满血角色变为受伤状态的问题；全部装备应用后保留服务端最终生命值，并刷新界面。

### zh_tw: 修正切換預設後的生命顯示

- 修正套用預設時逐件替換裝備，導致滿血角色變為受傷狀態的問題；全部裝備套用後保留伺服器最終生命值，並更新介面。

### ja_jp: プリセット切り替え後のHP表示を修正

- プリセット適用中の一時的な装備変更で満タンのHPが減る問題を修正しました。全スロットの適用後にサーバーの最終HPを保持し、表示を更新します。

### ko_kr: 프리셋 변경 후 체력 표시 수정

- 프리셋 적용 중 장비가 하나씩 바뀌면서 최대 체력 상태의 캐릭터 체력이 줄어드는 문제를 수정했습니다. 모든 장비 적용 후 서버의 최종 체력을 유지하고 화면을 갱신합니다.

## server 2.37.13+server.0.2.2 · 2026-10-25

> type: update
> migration: none

### en_us: Game card quests and ID card fixes

- Restore the introductory quests for Mirror War, Last Night and Evil Castle, and the quest chains in character and older event packs.
- Restore character-pack side quest previews and completion counts, and preserve quest progress and cutscene checkpoints after reconnecting.
- Award arena quest currencies correctly and prevent repeated quest completion from paying rewards twice.
- Fix saving a portrait ID card from the personal profile.

### zh_cn: 游戏卡任务与 ID 卡修复

- 补齐镜中之战、末日之书和恶魔城的入门任务，以及角色卡、旧活动卡的任务链。
- 恢复角色卡支线预览和通关计数，重连后保留任务进度与剧情检查点。
- 修复竞技玩法任务货币奖励发放，重复完成不会重复领奖。
- 修复在个人资料中保存竖屏 ID 卡失败的问题。

### zh_tw: 遊戲卡任務與 ID 卡修正

- 補齊鏡中之戰、末日之書與惡魔城的入門任務，以及角色卡、舊活動卡的任務鏈。
- 恢復角色卡支線預覽與通關計數，重新連線後保留任務進度及劇情檢查點。
- 修正競技玩法任務貨幣獎勵發放，重複完成不會重複領獎。
- 修正在個人資料中儲存直式 ID 卡失敗的問題。

### ja_jp: ゲームカセットのクエストとIDカードの修正

- 鏡戦争、ラストナイト、悪魔城の導入クエストと、キャラクター・過去イベントのカセットのクエストチェーンを復元しました。
- キャラクターカセットのサブクエスト表示とクリア数を修正し、再接続後もクエスト進行とシナリオのチェックポイントを保持します。
- 競技コンテンツのクエスト通貨報酬を正しく配布し、同じクエストの再精算で報酬が重複しないようにしました。
- プロフィールから縦向きのIDカードを保存できない問題を修正しました。

### ko_kr: 게임팩 퀘스트 및 ID 카드 수정

- 거울전쟁, 마물의 밤, 악마성의 도입 퀘스트와 캐릭터팩 및 이전 이벤트팩의 퀘스트 연계를 복원했습니다.
- 캐릭터팩 서브 퀘스트 미리 보기와 완료 횟수를 수정하고, 재접속 후에도 퀘스트 진행도와 스토리 체크포인트를 유지합니다.
- 경쟁 콘텐츠 퀘스트의 재화 보상을 올바르게 지급하고, 같은 퀘스트를 다시 정산해도 보상이 중복 지급되지 않도록 했습니다.
- 프로필에서 세로형 ID 카드를 저장하지 못하는 문제를 수정했습니다.

## client 2.37.13+client.0.2.12 · 2026-10-25

> type: update

### en_us: Field party, item stacks and story recovery fixes

- Preserve full character and costume identifiers when selecting the field party, preventing invalid selections and crashes.
- Fix automatic item stack refresh failing to initialize after the game update.
- Fix resuming an interrupted opening quest cutscene.

### zh_cn: 跑图队伍、物品堆叠与剧情恢复修复

- 修复选择跑图队伍时角色、服装编号被截断导致选择异常或卡退的问题。
- 修复游戏更新后物品堆叠自动刷新无法初始化的问题。
- 修复恢复未完成的开场任务剧情失败的问题。

### zh_tw: 跑圖隊伍、物品堆疊與劇情恢復修正

- 修正選擇跑圖隊伍時角色、服裝編號被截斷，導致選擇異常或遊戲退出的問題。
- 修正遊戲更新後物品堆疊自動重新整理無法初始化的問題。
- 修正恢復尚未完成的開場任務劇情失敗的問題。

### ja_jp: フィールド編成、アイテムスタックとシナリオ復帰の修正

- フィールド編成の選択時にキャラクターと衣装の識別番号が切り詰められ、選択異常やクラッシュが起きる問題を修正しました。
- ゲーム更新後にアイテムスタックの自動更新を初期化できない問題を修正しました。
- 中断した導入クエストのシナリオを再開できない問題を修正しました。

### ko_kr: 필드 편성, 아이템 스택 및 스토리 복구 수정

- 필드 편성을 선택할 때 캐릭터와 코스튬 식별 번호가 잘려 선택 오류나 게임 종료가 발생하는 문제를 수정했습니다.
- 게임 업데이트 후 아이템 스택 자동 새로 고침을 초기화하지 못하는 문제를 수정했습니다.
- 중단된 도입 퀘스트 스토리를 재개하지 못하는 문제를 수정했습니다.

## server 2.37.13+server.0.2.1 · 2026-10-24

> type: update
> migration: none

### en_us: Unlimited item stacks, farm quests and Evil Castle battle fixes

- The admin console's unlimited item stacks switch takes effect right away: matching items merge into one stack, and switching it off splits them back to the game's limits.
- The farm serves its quest chain, so the farm tutorial can finish and life quests pay their rewards.
- Farm food can be bought, cooked and eaten in bulk, objects can be moved across farm areas, and crops show the right growth stage.
- Evil Castle battles with a borrowed supporter or no costume settle correctly, and floor rewards only count finished runs and new victories.
- Field research that failed to load in some areas loads again.

### zh_cn: 不限物品堆叠、农场任务与恶魔城战斗修复

- 管理台的不限物品堆叠开关即时生效：同一物品合并为一堆，关闭后按游戏上限重新拆分。
- 农场提供任务链，农场教程可以完成，生活任务会发放奖励。
- 农场食物可以批量购买、烹饪和食用，物件可以跨区域移动，作物显示正确的生长阶段。
- 带借用支援角色或未装备服装的恶魔城战斗可以正常结算，楼层奖励只计算已完成的挑战和新的胜利。
- 部分区域无法载入的野外调查恢复正常。

### zh_tw: 不限物品堆疊、農場任務與惡魔城戰鬥修正

- 管理台的不限物品堆疊開關即時生效：同一物品合併為一堆，關閉後依遊戲上限重新拆分。
- 農場提供任務鏈，農場教學可以完成，生活任務會發放獎勵。
- 農場食物可以批次購買、烹飪與食用，物件可以跨區域移動，作物顯示正確的生長階段。
- 帶借用支援角色或未裝備服裝的惡魔城戰鬥可以正常結算，樓層獎勵只計算已完成的挑戰與新的勝利。
- 部分區域無法載入的野外調查恢復正常。

### ja_jp: スタック無制限、農場クエストと悪魔城バトルの修正

- 管理コンソールのスタック無制限スイッチがすぐに反映され、同じアイテムが一つにまとまり、オフにするとゲームの上限で分け直されます。
- 農場がクエストチェーンを提供し、農場チュートリアルを完了でき、ライフクエストの報酬を受け取れます。
- 農場の料理をまとめて購入・調理・食事でき、オブジェクトをエリアをまたいで移動でき、作物が正しい成長段階を表示します。
- 借りたサポーターや衣装なしの悪魔城バトルが正しく精算され、フロア報酬は完了した挑戦と新しい勝利のみを数えます。
- 一部のエリアで読み込めなかったフィールド調査が正常に戻りました。

### ko_kr: 아이템 스택 무제한, 농장 퀘스트 및 악마성 전투 수정

- 관리 콘솔의 아이템 스택 무제한 스위치가 바로 적용되어 같은 아이템이 하나로 합쳐지고, 끄면 게임 상한에 맞게 다시 나뉩니다.
- 농장이 퀘스트 체인을 제공하여 농장 튜토리얼을 완료할 수 있고 라이프 퀘스트 보상을 받을 수 있습니다.
- 농장 음식을 한꺼번에 구매, 요리, 섭취할 수 있고, 오브젝트를 구역을 넘어 이동할 수 있으며, 작물이 올바른 성장 단계를 표시합니다.
- 빌린 서포터나 코스튬 없이 진행한 악마성 전투가 올바르게 정산되고, 층 보상은 완료한 도전과 새로운 승리만 계산합니다.
- 일부 지역에서 불러오지 못하던 필드 조사가 정상으로 돌아왔습니다.

## client 2.37.13+client.0.2.11 · 2026-10-24

> type: update

### en_us: Item stacks update in game right away

- After the admin console switches unlimited item stacks on or off, merged or split stacks show up in the bag, storage and life items without logging in again.

### zh_cn: 物品堆叠即时刷新

- 在管理台开启或关闭不限物品堆叠后，背包、仓库和生活物品会立即显示合并或拆分后的结果，不用重新登录。

### zh_tw: 物品堆疊即時刷新

- 在管理台開啟或關閉不限物品堆疊後，背包、倉庫與生活物品會立即顯示合併或拆分後的結果，不用重新登入。

### ja_jp: アイテムスタックの即時反映

- 管理コンソールでスタック無制限をオン・オフすると、ログインし直さなくてもバッグ、倉庫、ライフアイテムにまとめた結果や分け直した結果がすぐに表示されます。

### ko_kr: 아이템 스택 즉시 반영

- 관리 콘솔에서 아이템 스택 무제한을 켜거나 끄면 다시 로그인하지 않아도 가방, 창고, 라이프 아이템에 합치거나 나눈 결과가 바로 표시됩니다.

## client 2.37.13+client.0.2.10 · 2026-10-24

> type: update

### en_us: Guild raid introduction and costume settings

- Fix the guild raid introduction checkpoint and replay an unfinished introduction after reconnecting.
- Preserve full character and costume identifiers when automatically adding a newly acquired costume to the field party.
- Fix the friend online indicator failing to initialize.

### zh_cn: 公会联合战介绍与服装设置修复

- 修复公会联合战入场介绍的剧情检查点，重连后可重新播放未完成的介绍。
- 修复新服装自动加入跑图队伍时角色和服装编号被截断的问题。
- 修复好友在线标记初始化失败的问题。

### zh_tw: 公會聯合戰介紹與服裝設定修正

- 修正公會聯合戰入場介紹的劇情檢查點，重新連線後可重播未完成的介紹。
- 修正新服裝自動加入跑圖隊伍時角色與服裝編號被截斷的問題。
- 修正好友上線標記初始化失敗的問題。

### ja_jp: ギルドレイドの導入と衣装設定の修正

- ギルドレイドの導入チェックポイントを修正し、再接続後に未完了の導入を最初から再生できるようにしました。
- 新しい衣装をフィールド編成に自動追加する際、キャラクターと衣装の識別番号が切り詰められる問題を修正しました。
- フレンドのオンライン表示を初期化できない問題を修正しました。

### ko_kr: 길드 레이드 도입 및 코스튬 설정 수정

- 길드 레이드 도입 체크포인트를 수정하여 재접속 후 완료하지 못한 도입을 처음부터 재생할 수 있습니다.
- 새 코스튬을 필드 파티에 자동 추가할 때 캐릭터와 코스튬 식별 번호가 잘리는 문제를 수정했습니다.
- 친구 온라인 표시가 초기화되지 않는 문제를 수정했습니다.

## client 2.37.13+client.0.2.9 · 2026-10-23

> type: update

### en_us: Friend presence and connection fixes

- Show a green online indicator in the friend list.
- Fix the Square connection being repeatedly rejected.
- Remove the blinking debugger error icon while keeping error logs.

### zh_cn: 好友在线状态与连接修复

- 好友列表新增绿色在线标记。
- 修复虚拟广场连接被重复拒绝的问题。
- 移除闪烁的调试错误图标，错误日志继续保留。

### zh_tw: 好友上線狀態與連線修正

- 好友列表新增綠色上線標記。
- 修正虛擬廣場連線被重複拒絕的問題。
- 移除閃爍的除錯錯誤圖示，錯誤日誌繼續保留。

### ja_jp: フレンドのオンライン表示と接続修正

- フレンド一覧に緑色のオンライン表示を追加しました。
- 仮想広場への接続が繰り返し拒否される問題を修正しました。
- エラーログを残したまま、点滅するデバッガー通知アイコンを非表示にしました。

### ko_kr: 친구 접속 상태 및 연결 수정

- 친구 목록에 초록색 온라인 표시를 추가했습니다.
- 가상 광장 연결이 반복해서 거부되는 문제를 수정했습니다.
- 오류 로그는 유지하면서 깜박이는 디버거 오류 아이콘을 숨겼습니다.

## server 2.37.13+server.0.2.0 · 2026-10-23

> type: update
> migration: none

### en_us: Brown Dust II 2.37.13, guild raid overkill and console permissions

- Support Brown Dust II 2.37.13 with schedules from the current official events.
- Guild raid standings break score ties with the overkill of each guild's top-scoring members.
- The console can mail every currency the game credits, including the Cafeteria and decoration coins.
- Administrators no longer receive mail access by default; with it they can only mail their own account, and only the owner chooses other recipients.
- A server that cannot serve its client patch plan now tells the launcher why.

### zh_cn: 适配 2.37.13，公会讨伐超杀与管理台权限

- 适配棕色尘埃2 2.37.13，排期更新为官方当前活动。
- 公会讨伐排名在分数相同时，按各公会得分最高成员的超杀值决定先后。
- 管理台可以寄送游戏能入账的全部货币，包括格鲁菲之星和装饰币。
- 任命管理员不再默认获得邮件权限；获得后也只能给自己的账号寄送，只有服主可以选择其他收件人。
- 服务器无法提供客户端补丁计划时，会告诉启动器具体原因。

### zh_tw: 支援 2.37.13，公會討伐超殺與管理台權限

- 支援棕色塵埃2 2.37.13，排程更新為官方目前的活動。
- 公會討伐排名在分數相同時，依各公會得分最高成員的超殺值決定先後。
- 管理台可以寄送遊戲能入帳的所有貨幣，包括格魯菲之星與裝飾幣。
- 任命管理員不再預設取得郵件權限；取得後也只能寄給自己的帳號，只有服主可以選擇其他收件人。
- 伺服器無法提供用戶端修補計畫時，會告訴啟動器具體原因。

### ja_jp: 2.37.13 対応、ギルド討伐のオーバーキルと管理画面の権限

- ブラウンダスト2 2.37.13 に対応し、スケジュールを公式の現行イベントに更新しました。
- ギルド討伐の順位は、スコアが同じ場合に各ギルドの上位メンバーのオーバーキル値で決まります。
- 管理画面から、ゲームが付与できるすべての通貨（食堂コインや装飾コインを含む）を送れるようになりました。
- 管理者には既定でメール権限が付与されなくなりました。付与された場合も自分のアカウントにのみ送れ、ほかの受取人を選べるのはサーバー主だけです。
- サーバーがクライアントパッチ計画を提供できない場合、その理由をランチャーに伝えます。

### ko_kr: 2.37.13 지원, 길드 토벌 오버킬 및 관리 콘솔 권한

- 브라운더스트2 2.37.13을 지원하며 일정을 공식 현재 이벤트로 갱신했습니다.
- 길드 토벌 순위는 점수가 같을 때 각 길드 상위 멤버의 오버킬 값으로 결정됩니다.
- 관리 콘솔에서 게임이 지급할 수 있는 모든 재화(식당 코인, 장식 코인 포함)를 보낼 수 있습니다.
- 관리자는 더 이상 기본으로 메일 권한을 받지 않으며, 권한이 있어도 자신의 계정에만 보낼 수 있습니다. 다른 수신자는 서버 주인만 선택할 수 있습니다.
- 서버가 클라이언트 패치 계획을 제공하지 못하면 그 이유를 런처에 알려 줍니다.

## client 2.37.13+client.0.2.8 · 2026-10-23

> type: update

### en_us: Brown Dust II 2.37.13 and clearer errors

- Support Brown Dust II 2.37.13.
- When the server refuses a download or update, the launcher now shows the server's own reason instead of only an HTTP status code.

### zh_cn: 适配 2.37.13，错误提示更清楚

- 适配棕色尘埃2 2.37.13。
- 服务器拒绝下载或更新时，启动器会显示服务器给出的具体原因，而不再只显示 HTTP 状态码。

### zh_tw: 支援 2.37.13，錯誤提示更清楚

- 支援棕色塵埃2 2.37.13。
- 伺服器拒絕下載或更新時，啟動器會顯示伺服器提供的具體原因，而不再只顯示 HTTP 狀態碼。

### ja_jp: 2.37.13 対応とわかりやすいエラー表示

- ブラウンダスト2 2.37.13 に対応しました。
- サーバーがダウンロードや更新を拒否した場合、HTTP ステータスコードだけでなくサーバーが示した理由を表示します。

### ko_kr: 2.37.13 지원 및 오류 안내 개선

- 브라운더스트2 2.37.13을 지원합니다.
- 서버가 다운로드나 업데이트를 거부하면 HTTP 상태 코드 대신 서버가 알려 준 구체적인 이유를 표시합니다.

## client 2.36.7+client.0.2.7 · 2026-10-21

> type: update

### en_us: Local preset migration

- Migrate saved local inventory references before game startup to preserve talent shortcuts and party presets after inventory identifiers change.

### zh_cn: 本地预设迁移

- 启动游戏前迁移本地保存的背包引用，避免实例编号调整后天赋快捷栏与配队预设失效。

### zh_tw: 本地預設遷移

- 啟動遊戲前遷移本機儲存的背包引用，避免實例編號調整後天賦快捷欄與隊伍預設失效。

### ja_jp: ローカルプリセットの移行

- ゲーム起動前に保存済みのインベントリ参照を移行し、識別子変更後も才能ショートカットと編成プリセットを保持します。

### ko_kr: 로컬 프리셋 이전

- 게임 시작 전에 저장된 인벤토리 참조를 이전하여 식별자 변경 후에도 재능 단축 슬롯과 편성 프리셋을 유지합니다.

## client 2.36.7+client.0.2.6 · 2026-10-20

> type: update

### en_us: Supporter identity and battle recovery

- Fix borrowed supporters replacing an owned character when their inventory identifiers collide.
- Preserve the borrowed supporter's character data and selected slot when resuming a battle.

### zh_cn: 助战角色与战斗恢复修复

- 修复助战与自有角色的背包实例编号冲突，导致自有角色被错误替换的问题。
- 恢复战斗时保留借用助战的角色数据和实际选择的槽位。

### zh_tw: 助戰角色與戰鬥恢復修復

- 修復助戰與自有角色的背包實例編號衝突，導致自有角色被錯誤替換的問題。
- 恢復戰鬥時保留借用助戰的角色資料與實際選擇的欄位。

### ja_jp: 助っ人と戦闘復帰の修正

- 所持キャラクターと助っ人のインベントリ識別子が重複し、所持キャラクターが誤って置き換わる問題を修正しました。
- 戦闘再開時に、借りた助っ人のキャラクターデータと選択したスロットを保持します。

### ko_kr: 지원 캐릭터 및 전투 복구 수정

- 보유 캐릭터와 지원 캐릭터의 인벤토리 식별자가 중복되어 보유 캐릭터가 잘못 교체되는 문제를 수정했습니다.
- 전투 재개 시 빌린 지원 캐릭터의 데이터와 선택한 슬롯을 유지합니다.

## client 2.36.7+client.0.2.5 · 2026-10-20

> type: update

### en_us: Story replay and battle preparation

- Fix completed story replays incorrectly showing a story recovery failure.
- Preserve the combat party when borrowing a supporter fails before the first turn, preventing an empty formation and unresponsive battle controls.

### zh_cn: 剧情回放与战斗布阵修复

- 修复回放已完成剧情时误报剧情恢复失败的问题。
- 修复首回合开始前借用支援失败后队伍被清空、战斗布阵卡住的问题。

### zh_tw: 劇情回放與戰鬥佈陣修復

- 修復回放已完成劇情時誤報劇情恢復失敗的問題。
- 修復首回合開始前借用支援失敗後隊伍被清空、戰鬥佈陣卡住的問題。

### ja_jp: ストーリー再生と戦闘準備の修正

- クリア済みストーリーの再生時に、ストーリーの復元に失敗したと表示される問題を修正しました。
- 最初のターン開始前に助っ人の借用が失敗すると、編成が空になり戦闘画面を操作できなくなる問題を修正しました。

### ko_kr: 스토리 다시보기 및 전투 편성 수정

- 완료한 스토리를 다시 볼 때 스토리 복구 실패가 표시되는 문제를 수정했습니다.
- 첫 턴 시작 전에 지원 캐릭터 대여가 실패하면 편성이 비워지고 전투 화면이 멈추는 문제를 수정했습니다.

## client 2.36.7+client.0.2.4 · 2026-10-19

> type: update

### en_us: Download progress and story battle recovery

- Show game and resource download progress during preparation.
- Improve resource downloads and resume handling.
- Add BrownDustX character mod loading acceleration.
- Fix story battles getting stuck when the combat party is exhausted, including recovery and inn return.

### zh_cn: 下载进度与剧情战斗恢复

- 准备游戏时显示游戏和资源的下载进度。
- 改进资源下载与断点续传处理。
- 加入 BrownDustX 角色模组加载加速。
- 修复战斗队伍全部虚脱时剧情入战卡住，补全恢复与返回旅馆流程。

### zh_tw: 下載進度與劇情戰鬥恢復

- 準備遊戲時顯示遊戲與資源下載進度。
- 改善資源下載與續傳處理。
- 加入 BrownDustX 角色模組載入加速。
- 修復戰鬥隊伍全員虛脫時劇情入戰卡住，補全恢復與返回旅館流程。

### ja_jp: ダウンロード進捗とストーリー戦闘の復帰

- 準備中にゲームとリソースのダウンロード進捗を表示します。
- リソースのダウンロードと再開処理を改善しました。
- BrownDustX のキャラクターMOD読み込みを高速化します。
- 戦闘パーティー全員が戦闘不能の場合にストーリー戦闘へ進めなくなる問題を修正し、回復と宿屋への帰還処理を補いました。

### ko_kr: 다운로드 진행 상황 및 스토리 전투 복구

- 준비 중 게임과 리소스 다운로드 진행 상황을 표시합니다.
- 리소스 다운로드와 이어받기 처리를 개선했습니다.
- BrownDustX 캐릭터 모드 로딩 가속을 추가했습니다.
- 전투 파티 전원이 탈진한 경우 스토리 전투에서 멈추는 문제를 수정하고 회복 및 여관 복귀 흐름을 보완했습니다.

## client 2.36.7+client.0.2.3 · 2026-10-18

> type: update

### en_us: Launch reliability

- Launching and preparing the game now wait for a background update check or download to finish instead of failing with "Another update operation is in progress".
- Checking for updates waits for a running background check.
- Game and resource downloads started from Launch are no longer cut off after 12 seconds.
- The launcher log now records what each update check found, every file it downloads, the server's requirement and what was installed.

### zh_cn: 启动稳定性

- 启动和准备游戏时会等待后台的更新检查或下载完成，不再报“另一项更新操作正在进行”。
- 手动检查更新会等待正在进行的后台检查。
- 从“启动”触发的游戏与资源下载不再在 12 秒后被中断。
- 启动器日志会记录每次检查更新发现了什么、下载的每个文件、服务器的要求以及安装了什么。

### zh_tw: 啟動穩定性

- 啟動與準備遊戲時會等待背景的更新檢查或下載完成，不再出現「另一項更新操作正在進行」。
- 手動檢查更新會等待進行中的背景檢查。
- 從「啟動」觸發的遊戲與資源下載不再於 12 秒後中斷。
- 啟動器記錄會寫明每次檢查更新發現了什麼、下載的每個檔案、伺服器的要求以及安裝了什麼。

### ja_jp: 起動の安定性

- ゲームの起動と準備は、バックグラウンドの更新確認やダウンロードの完了を待つようになり、「別の更新操作が実行中です」で失敗しなくなりました。
- 手動の更新確認は、実行中のバックグラウンド確認の完了を待ちます。
- 起動から始まったゲームとリソースのダウンロードが 12 秒で中断されなくなりました。
- ランチャーのログに、更新確認で見つかった内容、ダウンロードした各ファイル、サーバーの要件、インストールした内容を記録します。

### ko_kr: 실행 안정성

- 게임 실행과 준비가 백그라운드 업데이트 확인이나 다운로드가 끝날 때까지 기다리며, 더 이상 '다른 업데이트 작업이 진행 중입니다'로 실패하지 않습니다.
- 수동 업데이트 확인은 진행 중인 백그라운드 확인을 기다립니다.
- 실행에서 시작된 게임 및 리소스 다운로드가 12초 후에 중단되지 않습니다.
- 런처 로그에 업데이트 확인 결과, 다운로드한 각 파일, 서버 요구 사항, 설치한 내용을 기록합니다.

## client 2.36.7+client.0.2.2 · 2026-10-18

> type: update

### en_us: Installation and compatibility diagnostics

- Allow a new installation location during first-time setup, then download and prepare the game directly from the launcher.
- Reuse verified downloads and installed files, repair missing or changed files individually, and avoid repeated catalog processing and unchanged configuration writes.
- Preserve launcher patches when preparing again and reuse complete BepInEx installations.
- Add detailed compatibility diagnostics for connection failures, invalid responses, plugin versions and game resource requirements.

### zh_cn: 安装准备与兼容性诊断

- 首次设置支持选择新的安装位置，无需提前安装游戏，进入启动器即可下载并准备。
- 复用已校验的下载与安装文件，按文件修复缺失或变化，避免重复处理资源目录及改写相同配置。
- 重复准备保留启动器补丁，并复用完整的 BepInEx 安装。
- 补全兼容性检查日志，区分连接失败、响应无效、插件版本及游戏资源要求。

### zh_tw: 安裝準備與相容性診斷

- 首次設定支援選擇新的安裝位置，無需預先安裝遊戲，進入啟動器即可下載並準備。
- 重用已驗證的下載與安裝檔案，逐檔修復缺少或變動的內容，避免重複處理資源目錄及寫入相同設定。
- 重複準備會保留啟動器修補，並重用完整的 BepInEx 安裝。
- 補全相容性檢查記錄，區分連線失敗、回應無效、插件版本及遊戲資源要求。

### ja_jp: インストールと互換性の診断

- 初回設定で新しいインストール先を選択し、ゲームがなくてもランチャーからダウンロードと準備を行えるようにしました。
- 検証済みのダウンロードとファイルを再利用し、欠落・変更されたファイルのみを修復します。カタログの重複処理と同一設定の書き直しを削減しました。
- 再準備時もランチャーのパッチを保持し、導入済みの BepInEx を再利用します。
- 接続失敗、不正な応答、プラグインのバージョン、ゲームリソースの要件を区別する診断ログを追加しました。

### ko_kr: 설치 준비 및 호환성 진단

- 처음 설정할 때 새 설치 위치를 선택하고, 게임이 없어도 런처에서 다운로드와 준비를 진행할 수 있습니다.
- 검증된 다운로드와 설치 파일을 재사용하고 누락되거나 변경된 파일만 복구합니다. 카탈로그 중복 처리와 동일한 설정 쓰기를 줄였습니다.
- 다시 준비할 때 런처 패치를 유지하고 완전히 설치된 BepInEx를 재사용합니다.
- 연결 실패, 잘못된 응답, 플러그인 버전 및 게임 리소스 요구 사항을 구분하는 진단 로그를 추가했습니다.

## server 2.36.7+server.0.2.0 · 2026-10-15

> type: update
> migration: none

### zh_cn: 玩法补全

- 装备支持制作后强化、制作后分解和强化后分解，补全装备仓库存取与升阶购买。
- 补全道具锁定、解锁、丢弃及仓库存取，保留数量和属性并检查使用限制。
- 补全角色升阶、临时伙伴到期清理、服装强化、万能强化及已解锁技能潜能的锁定与解锁。
- 伙伴关系随共同参战结果结算，支持羁绊阶段奖励及满关系伙伴剧情奖励，进度持久保存。
- 补全未完成战斗恢复、上一蓝方回合回退和放弃战斗；魔兽追踪、公会突袭支持作战记录与最高伤害统计。
- 镜中之战支持实际回合重放、进攻和防守阵容战绩分别重置；补全胜利阵容推荐、战力排序、已拥有角色筛选及分享设置。
- 补全广场每日奖励、个人及全服雕像击打统计、已结算赛季排名雕像展示和每日奖励。
- 捕鱼笼支持离线累计、奖励预览、领取鱼类或自动出售及钓鱼经验结算，修正出售价格取整。

### en_us: Gameplay additions

- Added craft-to-upgrade, craft-to-dismantle and upgrade-to-dismantle equipment actions, equipment storage and eligible rank-up purchases.
- Added item locking, unlocking, discarding and storage transfers, preserving quantities and properties and enforcing item restrictions.
- Added character promotion, expired temporary companion cleanup, costume and universal upgrades, and locking or unlocking acquired skill potentials.
- Partner relationships now settle with shared battle results. Solidarity milestone and maximum-relationship partner story rewards retain their progress.
- Added unfinished battle recovery, rollback to the previous allied turn and abandonment. Fiend Hunt and Guild Raid now support action records and best-damage statistics.
- Mirror Wars replays now use actual battle turns, with separate attack and defense record resets. Added winning-team recommendations, power sorting, an owned-character filter and sharing preferences.
- Added daily square rewards, personal and server-wide statue hit counts, settled-season ranking statue displays and daily rewards.
- Fishing traps now accumulate catches offline, preview rewards, deliver fish or sell them automatically, and award fishing experience. Corrected sale-price rounding.

### zh_tw: 玩法補全

- 裝備支援製作後強化、製作後分解和強化後分解，補全裝備倉庫存取與升階購買。
- 補全道具鎖定、解鎖、丟棄及倉庫存取，保留數量和屬性並檢查使用限制。
- 補全角色升階、臨時夥伴到期清理、服裝強化、萬能強化及已解鎖技能潛能的鎖定與解鎖。
- 夥伴關係隨共同參戰結果結算，支援羈絆階段獎勵及滿關係夥伴劇情獎勵，進度持久保存。
- 補全未完成戰鬥恢復、上一藍方回合回退和放棄戰鬥；魔獸追蹤、公會突襲支援作戰記錄與最高傷害統計。
- 鏡中之戰支援實際回合重播、進攻和防守陣容戰績分別重置；補全勝利陣容推薦、戰力排序、已擁有角色篩選及分享設定。
- 補全廣場每日獎勵、個人及全服雕像擊打統計、已結算賽季排名雕像展示和每日獎勵。
- 捕魚籠支援離線累積、獎勵預覽、領取魚類或自動出售及釣魚經驗結算，修正出售價格取整。

### ja_jp: ゲームプレイ機能の追加

- 装備の製作後強化、製作後分解、強化後分解に対応し、装備倉庫への出し入れと対象装備のランクアップ購入を追加しました。
- アイテムのロック、解除、廃棄、倉庫への移動を追加しました。数量と属性を保持し、使用制限を確認します。
- キャラクターの昇級、期限切れの一時的な仲間の整理、コスチューム強化、万能強化、解放済みスキル潜在能力のロックと解除を追加しました。
- 共に参加した戦闘結果に応じてパートナー関係を更新し、絆段階報酬と最大関係のパートナーストーリー報酬の進捗を保存します。
- 未完了の戦闘の復元、前の味方ターンへの巻き戻し、戦闘の放棄を追加しました。魔獣追跡とギルドレイドでは行動記録と最高ダメージを保存します。
- 鏡戦争のリプレイを実際のターンに対応させ、攻撃・防御編成の戦績を個別にリセットできます。勝利編成のおすすめ、戦闘力順、所持キャラクターのみの絞り込み、共有設定を追加しました。
- 広場のデイリー報酬、個人・サーバー全体の彫像攻撃回数、確定済みシーズンのランキング彫像とデイリー報酬を追加しました。
- 漁獲かごのオフライン蓄積、報酬確認、魚の受け取り・自動売却、釣り経験値の精算に対応し、売却価格の丸めを修正しました。

### ko_kr: 게임 플레이 기능 추가

- 장비 제작 후 강화, 제작 후 분해, 강화 후 분해를 지원하고 장비 창고 입출고와 대상 장비의 등급 상승 구매를 추가했습니다.
- 아이템 잠금, 잠금 해제, 버리기와 창고 이동을 추가했습니다. 수량과 속성을 유지하고 사용 제한을 확인합니다.
- 캐릭터 승급, 만료된 임시 동료 정리, 코스튬 강화와 만능 강화, 해금한 스킬 잠재력의 잠금 및 해제를 추가했습니다.
- 함께 참여한 전투 결과에 따라 파트너 관계를 정산하고, 유대 단계 보상과 최대 관계 파트너 스토리 보상 진행도를 저장합니다.
- 미완료 전투 복구, 이전 아군 턴으로 되돌리기와 전투 포기를 추가했습니다. 마물 추적과 길드 레이드는 행동 기록과 최고 피해량을 저장합니다.
- 거울전쟁 다시보기가 실제 전투 턴을 사용하며 공격·방어 편성 전적을 각각 초기화할 수 있습니다. 승리 편성 추천, 전투력 정렬, 보유 캐릭터 필터와 공유 설정을 추가했습니다.
- 광장 일일 보상, 개인 및 서버 전체 조각상 타격 횟수, 정산된 시즌의 순위 조각상 표시와 일일 보상을 추가했습니다.
- 통발의 오프라인 어획 누적, 보상 미리보기, 물고기 수령 또는 자동 판매와 낚시 경험치 정산을 추가하고 판매 가격 반올림을 수정했습니다.

## client 2.36.7+client.0.2.1 · 2026-10-18

> type: update

### en_us: Launcher and checkpoints

- Added one-click Prepare to the launcher: it downloads required game files, installs BepInEx from the package, applies the patch and installs plugins.
- Fixed the launcher showing "Updating" while it was only checking before launch.
- Fixed battle and story checkpoints reporting the wrong battle mode and talk state.
- Bundled third-party notices for BepInEx, HarmonyX, Harmony, MonoMod and Mono.Cecil.

### zh_cn: 启动器与检查点

- 启动器新增“一键准备”：按需下载游戏文件、从自带包安装 BepInEx、打补丁并安装插件。
- 修复启动游戏前仅在检查时误显示“正在更新”的问题。
- 修复战斗与剧情检查点上报的战斗模式和对话状态不正确的问题。
- 随包附带 BepInEx、HarmonyX、Harmony、MonoMod 与 Mono.Cecil 的第三方许可声明。

### zh_tw: 啟動器與檢查點

- 啟動器新增「一鍵準備」：視需要下載遊戲檔案、從內建包安裝 BepInEx、套用修補並安裝插件。
- 修正啟動遊戲前僅在檢查時誤顯示「正在更新」的問題。
- 修正戰鬥與劇情檢查點回報的戰鬥模式和對話狀態不正確的問題。
- 隨包附上 BepInEx、HarmonyX、Harmony、MonoMod 與 Mono.Cecil 的第三方授權聲明。

### ja_jp: ランチャーとチェックポイント

- ランチャーに「まとめて準備」を追加しました。必要なゲームファイルのダウンロード、同梱パッケージからの BepInEx のインストール、パッチ適用、プラグインのインストールを行います。
- 起動前の確認中に「更新中」と表示される問題を修正しました。
- 戦闘とストーリーのチェックポイントが誤った戦闘モードと会話状態を送信する問題を修正しました。
- BepInEx、HarmonyX、Harmony、MonoMod、Mono.Cecil のサードパーティ通知を同梱しました。

### ko_kr: 런처 및 체크포인트

- 런처에 '한 번에 준비'를 추가했습니다. 필요한 게임 파일 다운로드, 패키지의 BepInEx 설치, 패치 적용, 플러그인 설치를 수행합니다.
- 실행 전 확인 중에 '업데이트 중'으로 표시되던 문제를 수정했습니다.
- 전투 및 스토리 체크포인트가 잘못된 전투 모드와 대화 상태를 보내던 문제를 수정했습니다.
- BepInEx, HarmonyX, Harmony, MonoMod, Mono.Cecil의 서드파티 고지문을 포함했습니다.

## client 2.36.7+client.0.2.0 · 2026-10-15

> type: update

### en_us: Battle recovery

- Added battle checkpoints to support unfinished battle recovery and turn rollback.

### zh_cn: 战斗恢复

- 补全战斗检查点上报，支持未完成战斗恢复与回合回退。

### zh_tw: 戰鬥恢復

- 補全戰鬥檢查點回報，支援未完成戰鬥恢復與回合回退。

### ja_jp: 戦闘の復元

- 戦闘チェックポイントの送信を追加し、未完了の戦闘の復元とターンの巻き戻しに対応しました。

### ko_kr: 전투 복구

- 전투 체크포인트 전송을 추가하여 미완료 전투 복구와 턴 되돌리기를 지원합니다.
