; English is included by MyGo first and remains the fallback language.
; NSIS chooses a matching Windows display language automatically.
!insertmacro MUI_LANGUAGE "SimpChinese"
!insertmacro MUI_LANGUAGE "TradChinese"

LangString MYGO_DESKTOP_SHORTCUT ${LANG_SIMPCHINESE} "创建桌面快捷方式"
LangString MYGO_DESKTOP_SHORTCUT ${LANG_TRADCHINESE} "建立桌面捷徑"
