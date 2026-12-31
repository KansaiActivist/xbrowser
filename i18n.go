//go:build windows

package main

import (
	"fmt"
	"syscall"
)

var languages = []string{"ja", "en", "zh", "ko"}

func isLang(s string) bool {
	for _, l := range languages {
		if s == l {
			return true
		}
	}
	return false
}

func detectLanguage() string {
	p := syscall.NewLazyDLL("kernel32.dll").NewProc("GetUserDefaultUILanguage")
	if p.Find() != nil {
		return "en"
	}
	id, _, _ := p.Call()
	switch id & 0x3ff {
	case 0x11:
		return "ja"
	case 0x04:
		return "zh"
	case 0x12:
		return "ko"
	}
	return "en"
}

var goStrings = map[string][4]string{
	"menu_new_tab":     {"新しいタブ", "New tab", "新标签页", "새 탭"},
	"menu_profile_new": {"プロファイルを選んで新しいタブ", "New tab with profile", "选择配置文件新建标签页", "프로필을 골라 새 탭"},
	"profile_default":  {"Default(通常)", "Default (standard)", "Default(默认)", "Default(기본)"},
	"menu_profile_add": {"新しいプロファイルを追加…", "Add new profile…", "添加新配置文件…", "새 프로필 추가…"},
	"menu_close_tab":   {"このタブを閉じる", "Close this tab", "关闭此标签页", "이 탭 닫기"},
	"menu_tab_profile": {"このタブのプロファイル(現在: %s)", "Profile for this tab (current: %s)", "此标签页的配置文件(当前:%s)", "이 탭의 프로필(현재: %s)"},
	"menu_settings":    {"設定", "Settings", "设置", "설정"},
	"menu_translate":   {"選択中のテキストを翻訳", "Translate selected text", "翻译所选文本", "선택한 텍스트 번역"},
	"menu_start":       {"スタートページを開く", "Open start page", "打开起始页", "시작 페이지 열기"},
	"menu_zoom_reset":  {"拡大率を100%に戻す", "Reset zoom to 100%", "将缩放恢复为 100%", "확대율을 100%로 되돌리기"},

	"ib_title":  {"新しいプロファイル", "New profile", "新配置文件", "새 프로필"},
	"ib_prompt": {"プロファイル名(例: 仕事用、サブ垢1 など):", "Profile name (e.g. Work, Account 2):", "配置文件名称(例如:工作、小号1):", "프로필 이름(예: 업무용, 서브계정1):"},
	"ib_cancel": {"キャンセル", "Cancel", "取消", "취소"},

	"err_webview2": {
		"WebView2 ランタイムの初期化に失敗しました。\r\nMicrosoft Edge WebView2 Runtime をインストールしてください。",
		"Failed to initialize the WebView2 runtime.\r\nPlease install the Microsoft Edge WebView2 Runtime.",
		"WebView2 运行时初始化失败。\r\n请安装 Microsoft Edge WebView2 Runtime。",
		"WebView2 런타임을 초기화하지 못했습니다.\r\nMicrosoft Edge WebView2 Runtime을 설치해 주세요.",
	},

	"discord_state":  {"閲覧中", "Browsing", "浏览中", "탐색 중"},
	"title_offline":  {"オフライン", "Offline", "离线", "오프라인"},
	"title_new":      {"新しいタブ", "New tab", "新标签页", "새 탭"},
	"title_settings": {"設定", "Settings", "设置", "설정"},
	"title_start":    {"スタートページ", "Start page", "起始页", "시작 페이지"},

	"toast_exists":   {"「%s」は既にあります", "\"%s\" already exists", "“%s”已存在", "\"%s\"은(는) 이미 있습니다"},
	"toast_toolong":  {"プロファイル名は30文字以内にしてください", "Profile names must be 30 characters or fewer", "配置文件名称不能超过 30 个字符", "프로필 이름은 30자 이내여야 합니다"},
	"toast_added":    {"プロファイル「%s」を追加しました", "Added profile \"%s\"", "已添加配置文件“%s”", "프로필 \"%s\"을(를) 추가했습니다"},
	"toast_renamed":  {"プロファイル名を「%s」に変更しました", "Renamed profile to \"%s\"", "已将配置文件重命名为“%s”", "프로필 이름을 \"%s\"(으)로 변경했습니다"},
	"toast_limit":    {"プロファイルは50個までです", "You can have up to 50 profiles", "配置文件最多 50 个", "프로필은 최대 50개까지입니다"},
	"toast_bad_name": {"プロファイル名を入力してください", "Please enter a profile name", "请输入配置文件名称", "프로필 이름을 입력해 주세요"},
	"toast_removed":  {"プロファイル「%s」を削除しました", "Removed profile \"%s\"", "已删除配置文件“%s”", "프로필 \"%s\"을(를) 삭제했습니다"},

	"pick_title":          {"背景に使う画像を選択", "Choose a background image", "选择背景图片", "배경으로 사용할 이미지 선택"},
	"pick_filter":         {"画像ファイル", "Image files", "图片文件", "이미지 파일"},
	"toast_protocol_on":   {"共有の受け付けを有効にしました", "Share handling enabled", "已启用分享接收", "공유 받기를 켰습니다"},
	"toast_protocol_off":  {"共有の受け付けを解除しました", "Share handling disabled", "已关闭分享接收", "공유 받기를 껐습니다"},
	"plug_confirm_title":  {"プラグインを有効にしますか?", "Enable this plugin?", "要启用此插件吗?", "플러그인을 켜시겠습니까?"},
	"plug_confirm":        {"「%s」を有効にします。\n\nプラグインは対象サイトのページ内で自由にスクリプトを実行でき、ログイン中のページの内容を読み取ったり操作したりできます。信頼できる提供元のものだけを有効にしてください。\n\nアプリ内で開くサイトに追加: %s\n\n有効にしますか?", "Enable \"%s\"?\n\nPlugins can run scripts freely inside the pages they target and can read or act on pages you are signed in to. Enable only plugins from sources you trust.\n\nSites added to the app: %s\n\nEnable it?", "启用“%s”?\n\n插件可在目标网站页面内运行任意脚本,并能读取或操作你已登录的页面。请只启用可信来源的插件。\n\n将加入应用内打开的网站:%s\n\n要启用吗?", "\"%s\"을(를) 켭니다.\n\n플러그인은 대상 사이트 페이지에서 스크립트를 자유롭게 실행하며, 로그인한 페이지의 내용을 읽거나 조작할 수 있습니다. 신뢰할 수 있는 것만 켜세요.\n\n앱에서 열 사이트 추가: %s\n\n켜시겠습니까?"},
	"ext_pick_title":      {"拡張機能の manifest.json を選択", "Select the extension's manifest.json", "选择扩展的 manifest.json", "확장 프로그램의 manifest.json 선택"},
	"ext_confirm_title":   {"拡張機能を追加しますか?", "Add this extension?", "要添加此扩展吗?", "이 확장 프로그램을 추가하시겠습니까?"},
	"ext_confirm":         {"「%s」を追加します。\n\n拡張機能は、ログイン中の X を含むページの内容を読み取ったり操作したりできる場合があります。信頼できる提供元のものだけを追加してください。\n\n要求している権限・対象: %s\n\n追加しますか?", "Add \"%s\"?\n\nExtensions may read and act on pages, including X while you are signed in. Add only extensions from sources you trust.\n\nRequested permissions and sites: %s\n\nAdd it?", "添加“%s”?\n\n扩展可能读取并操作网页内容,包括你已登录的 X。请只添加可信来源的扩展。\n\n请求的权限和网站:%s\n\n要添加吗?", "\"%s\"을(를) 추가합니다.\n\n확장 프로그램은 로그인한 X를 포함한 페이지를 읽거나 조작할 수 있습니다. 신뢰할 수 있는 것만 추가하세요.\n\n요청 권한 및 사이트: %s\n\n추가하시겠습니까?"},
	"toast_store_input":   {"ストアの拡張機能ページの URL か ID を入力してください", "Enter a store extension page URL or ID", "请输入商店扩展页面的网址或 ID", "스토어 확장 프로그램 페이지 URL 또는 ID를 입력하세요"},
	"toast_store_busy":    {"別の拡張機能をダウンロード中です", "Another download is in progress", "正在下载另一个扩展", "다른 확장 프로그램을 다운로드 중입니다"},
	"toast_store_start":   {"ダウンロードしています…", "Downloading…", "正在下载…", "다운로드 중…"},
	"toast_store_fail":    {"ストアから追加できませんでした", "Could not add it from the store", "无法从商店添加", "스토어에서 추가할 수 없습니다"},
	"toast_store_done":    {"「%s」を追加しました。ページを再読み込みすると反映されます", "Added \"%s\". Reload pages to apply.", "已添加“%s”。重新加载页面后生效。", "\"%s\"을(를) 추가했습니다. 페이지를 새로 고치면 적용됩니다"},
	"menu_ext_options":    {"%s の設定", "%s options", "%s 选项", "%s 옵션"},
	"menu_ext_hide":       {"ツールバーに表示しない", "Hide from toolbar", "从工具栏中隐藏", "도구 모음에서 숨기기"},
	"menu_ext_toolbar":    {"ツールバーに表示", "Show in toolbar", "在工具栏中显示", "도구 모음에 표시"},
	"menu_ext_open":       {"開く", "Open", "打开", "열기"},
	"menu_ext_settings":   {"拡張機能の設定", "Extension options", "扩展选项", "확장 프로그램 옵션"},
	"ext_open_confirm":    {"拡張機能「%s」が %s を開こうとしています。\n\n「はい」: XBrowser 内で開く(X と同じプロファイルを使います。拡張機能へのログインはこちら)\n「いいえ」: 既定のブラウザーで開く\n「キャンセル」: 開かない", "The extension \"%s\" wants to open %s.\n\nYes: open in XBrowser (same profile as X; use this to sign in to the extension)\nNo: open in your default browser\nCancel: do not open", "扩展“%s”要打开 %s。\n\n是:在 XBrowser 中打开(与 X 使用同一配置文件;登录扩展请选此项)\n否:在默认浏览器中打开\n取消:不打开", "확장 프로그램 \"%s\"이(가) %s을(를) 열려고 합니다.\n\n예: XBrowser에서 열기(X와 같은 프로필 사용, 확장 프로그램 로그인은 이쪽)\n아니요: 기본 브라우저에서 열기\n취소: 열지 않음"},
	"menu_reload_key":     {"再読み込み (Ctrl+R)", "Reload (Ctrl+R)", "重新加载 (Ctrl+R)", "새로고침 (Ctrl+R)"},
	"tip_back":            {"戻る", "Back", "后退", "뒤로"},
	"tip_forward":         {"進む", "Forward", "前进", "앞으로"},
	"tip_minimize":        {"最小化", "Minimize", "最小化", "최소화"},
	"tip_maximize":        {"最大化", "Maximize", "最大化", "최대화"},
	"tip_restore":         {"元のサイズに戻す", "Restore", "还原", "이전 크기로"},
	"tip_close":           {"閉じる", "Close", "关闭", "닫기"},
	"tip_zoom_out":        {"縮小", "Zoom out", "缩小", "축소"},
	"tip_zoom_in":         {"拡大", "Zoom in", "放大", "확대"},
	"tip_theme":           {"テーマを切り替える", "Switch theme", "切换主题", "테마 전환"},
	"tip_address":         {"アドレス・検索", "Address and search", "地址和搜索", "주소 및 검색"},
	"tip_extensions":      {"拡張機能", "Extensions", "扩展", "확장 프로그램"},
	"tray_open":           {"XBrowserを開く", "Open XBrowser", "打开 XBrowser", "XBrowser 열기"},
	"tray_quit":           {"終了", "Quit", "退出", "종료"},
	"menu_ext_manage":     {"拡張機能を管理", "Manage extensions", "管理扩展", "확장 프로그램 관리"},
	"toast_ext_bad":       {"このフォルダーの manifest.json を読み込めません", "Could not read manifest.json in this folder", "无法读取此文件夹中的 manifest.json", "이 폴더의 manifest.json을 읽을 수 없습니다"},
	"toast_ext_limit":     {"これ以上追加できません", "No more extensions can be added", "无法添加更多扩展", "더 이상 추가할 수 없습니다"},
	"toast_plugin_reload": {"プラグインを再読み込みしました(新しく開くタブから反映されます)", "Plugins reloaded (applies to tabs you open next)", "已重新加载插件(新打开的标签页生效)", "플러그인을 다시 불러왔습니다(새로 여는 탭부터 적용)"},
	"toast_exe_ok":        {"実行ファイルの場所を保存しました", "Saved the executable location", "已保存可执行文件位置", "실행 파일 위치를 저장했습니다"},
	"toast_exe_bad":       {"有効な .exe のフルパスを指定してください", "Enter a valid full path to an .exe file", "请指定有效的 .exe 完整路径", "유효한 .exe 전체 경로를 입력하세요"},
	"exe_pick_title":      {"XBrowserの実行ファイルを選択", "Select the XBrowser executable", "选择 XBrowser 可执行文件", "XBrowser 실행 파일 선택"},
	"exe_pick_filter":     {"実行ファイル", "Executable", "可执行文件", "실행 파일"},
	"toast_protocol_fail": {"登録を変更できませんでした", "Could not change the registration", "无法更改注册", "등록을 변경하지 못했습니다"},
	"toast_img_ok":        {"背景画像を設定しました", "Background image set", "已设置背景图片", "배경 이미지를 설정했습니다"},
	"toast_img_bad":       {"画像を読み込めませんでした", "Could not load the image", "无法读取图片", "이미지를 불러오지 못했습니다"},
	"toast_img_big":       {"画像が大きすぎます(20MBまで)", "The image is too large (max 20 MB)", "图片过大(最大 20MB)", "이미지가 너무 큽니다(최대 20MB)"},
}

func langIndex() int {
	for i, l := range languages {
		if l == cfg.Language {
			return i
		}
	}
	return 0
}

func T(key string, args ...any) string {
	v, ok := goStrings[key]
	if !ok {
		return key
	}
	s := v[langIndex()]
	if s == "" {
		s = v[1]
	}
	if len(args) > 0 {
		return fmt.Sprintf(s, args...)
	}
	return s
}
