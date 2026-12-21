package view

import "github.com/egoist/mygo/ui"

// 图标用内嵌 SVG：mygo 会把它们按文字颜色着色，因此写一次即可适配明暗主题。
func svgIcon(body string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">` + body + `</svg>`))
}

var (
	iconGrid   = svgIcon(`<rect x="3" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="3" width="7" height="7" rx="1.5"/><rect x="3" y="14" width="7" height="7" rx="1.5"/><rect x="14" y="14" width="7" height="7" rx="1.5"/>`)
	iconGlobe  = svgIcon(`<circle cx="12" cy="12" r="9"/><path d="M3 12h18"/><path d="M12 3c2.5 2.6 2.5 15.4 0 18"/><path d="M12 3c-2.5 2.6-2.5 15.4 0 18"/>`)
	iconFlask  = svgIcon(`<path d="M9 3h6"/><path d="M10 3v5l-5 9a2 2 0 0 0 1.7 3h10.6a2 2 0 0 0 1.7-3l-5-9V3"/>`)
	iconGauge  = svgIcon(`<path d="M3.5 12a8.5 8.5 0 1 1 17 0"/><path d="M12 12l4.2-3.6"/><path d="M4 16h2M18 16h2"/>`)
	iconClock  = svgIcon(`<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3.2 2"/>`)
	iconUser   = svgIcon(`<circle cx="12" cy="8" r="4"/><path d="M4 20c0-4 3.6-6 8-6s8 2 8 6"/>`)
	iconFolder = svgIcon(`<path d="M3 7.5A2.5 2.5 0 0 1 5.5 5H9l2 2h7.5A2.5 2.5 0 0 1 21 9.5v7A2.5 2.5 0 0 1 18.5 19h-13A2.5 2.5 0 0 1 3 16.5z"/>`)
	// iconGit 是分支图：Git 远程工作区入口与列表标识。
	iconGit    = svgIcon(`<circle cx="6" cy="5" r="2"/><circle cx="6" cy="19" r="2"/><circle cx="18" cy="7" r="2"/><path d="M6 7v10"/><path d="M6 11c0-2 2-4 4-4h6"/>`)
	iconPull   = svgIcon(`<path d="M18 6L6 18"/><path d="M6 9v9h9"/>`)
	iconPush   = svgIcon(`<path d="M6 18L18 6"/><path d="M9 6h9v9"/>`)
	iconSearch = svgIcon(`<circle cx="11" cy="11" r="6"/><path d="M20 20l-4.4-4.4"/>`)
	iconPlus   = svgIcon(`<path d="M12 5v14"/><path d="M5 12h14"/>`)
	iconSave   = svgIcon(`<path d="M5 4h10.5L20 8.5V20H5z"/><path d="M8.5 4v6h7V4"/><path d="M8.5 20v-5h7v5"/>`)
	iconSend   = svgIcon(`<path d="M4 12l16-8-6.2 16.2-2.6-6.2z"/>`)
	iconTrash  = svgIcon(`<path d="M4 7h16"/><path d="M9.5 7V5h5v2"/><path d="M6.5 7l1 13h9l1-13"/>`)
	iconCheck  = svgIcon(`<path d="M5 12.5l4.5 4.5L19 7"/>`)
	iconClose  = svgIcon(`<path d="M6 6l12 12"/><path d="M18 6L6 18"/>`)
	iconChev   = svgIcon(`<path d="M6 9.5l6 6 6-6"/>`)
	iconChevR  = svgIcon(`<path d="M9.5 6l6 6-6 6"/>`)
	iconCopy   = svgIcon(`<rect x="9" y="9" width="11" height="11" rx="2"/><path d="M15 5H5v10"/>`)
	iconWrap   = svgIcon(`<path d="M4 6h16"/><path d="M4 12h10a3 3 0 1 1 0 6H9"/><path d="M11 15l-2.5 3 2.5 3"/>`)
	iconZoom   = svgIcon(`<circle cx="11" cy="11" r="6"/><path d="M20 20l-4.4-4.4"/><path d="M8.5 11h5"/>`)
	iconPlay   = svgIcon(`<path d="M7 4.5l12.5 7.5L7 19.5z"/>`)
	iconStop   = svgIcon(`<rect x="6.5" y="6.5" width="11" height="11" rx="2"/>`)
	// 齿轮直接复用 bestuav-mygo 的 icons.Gear：lucide 轮廓、stroke 1.8、八齿。
	iconGear     = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round" d="M21.52 10.75 A9.6 9.6 0 0 1 21.52 13.25 L19.42 14.06 A7.7 7.7 0 0 1 18.7 15.79 L19.62 17.84 A9.6 9.6 0 0 1 17.84 19.62 L15.79 18.7 A7.7 7.7 0 0 1 14.06 19.42 L13.25 21.52 A9.6 9.6 0 0 1 10.75 21.52 L9.94 19.42 A7.7 7.7 0 0 1 8.21 18.7 L6.16 19.62 A9.6 9.6 0 0 1 4.38 17.84 L5.3 15.79 A7.7 7.7 0 0 1 4.58 14.06 L2.48 13.25 A9.6 9.6 0 0 1 2.48 10.75 L4.58 9.94 A7.7 7.7 0 0 1 5.3 8.21 L4.38 6.16 A9.6 9.6 0 0 1 6.16 4.38 L8.21 5.3 A7.7 7.7 0 0 1 9.94 4.58 L10.75 2.48 A9.6 9.6 0 0 1 13.25 2.48 L14.06 4.58 A7.7 7.7 0 0 1 15.79 5.3 L17.84 4.38 A9.6 9.6 0 0 1 19.62 6.16 L18.7 8.21 A7.7 7.7 0 0 1 19.42 9.94 L21.52 10.75 Z"/><circle cx="12" cy="12" r="3" fill="none" stroke="currentColor" stroke-width="1.8"/></svg>`))
	iconCode     = svgIcon(`<path d="M9 8l-4 4 4 4"/><path d="M15 8l4 4-4 4"/>`)
	iconInfo     = svgIcon(`<circle cx="12" cy="12" r="9"/><path d="M12 11v5"/><path d="M12 8h.01"/>`)
	iconVariable = svgIcon(`<path d="M8 4H7a2 2 0 0 0-2 2v3.5a2.5 2.5 0 0 1-2 2.5 2.5 2.5 0 0 1 2 2.5V18a2 2 0 0 0 2 2h1"/><path d="M16 4h1a2 2 0 0 1 2 2v3.5a2.5 2.5 0 0 0 2 2.5 2.5 2.5 0 0 0-2 2.5V18a2 2 0 0 1-2 2h-1"/>`)
	iconPanel    = svgIcon(`<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M9 4v16"/>`)
	iconSun      = svgIcon(`<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M2 12h2M20 12h2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/>`)
	iconMoon     = svgIcon(`<path d="M20 14.5A8.5 8.5 0 0 1 9.5 4a8.5 8.5 0 1 0 10.5 10.5z"/>`)
	iconCookie   = svgIcon(`<path d="M12 3a9 9 0 1 0 9 9 3.5 3.5 0 0 1-4.5-4.5A9 9 0 0 0 12 3z"/><circle cx="9" cy="10" r="1"/><circle cx="14" cy="14" r="1"/>`)
	iconLayout   = svgIcon(`<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M3 14h18"/><path d="M14 4v10"/>`)
	iconTerminal = svgIcon(`<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M7 9l3 3-3 3"/><path d="M13 15h4"/>`)
	// iconImport 是「导入」：向下箭头落进托盘。
	iconImport = svgIcon(`<path d="M12 3v11"/><path d="M7 10l5 5 5-5"/><path d="M4 20h16"/>`)
	// iconExport 是「导出」：向上箭头从托盘出发。
	iconExport  = svgIcon(`<path d="M12 16V4"/><path d="M7 9l5-5 5 5"/><path d="M4 20h16"/>`)
	iconRefresh = svgIcon(`<path d="M20 12a8 8 0 1 1-2.4-5.7"/><path d="M20 4v4h-4"/>`)
	// iconDownload 是「新版本下载」：向下箭头落进托盘。
	iconDownload = svgIcon(`<path d="M12 3v12"/><path d="M7.5 10.5L12 15l4.5-4.5"/><path d="M4 20h16"/>`)
	// iconEdit 是铅笔：Cookie 管理器里「编辑」用。
	iconEdit = svgIcon(`<path d="M4 20h4l11-11-4-4L4 16z"/><path d="M13.5 6.5l4 4"/>`)
	// iconToolbox 是工具集入口：带提手和横向分隔的工具箱。
	iconToolbox = svgIcon(`<rect x="3" y="8" width="18" height="12" rx="2"/><path d="M8 8V6a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/><path d="M3 13h18"/><path d="M10 13v2h4v-2"/>`)
)
