package views

import "github.com/egoist/mygo/ui"

// Lilt's own marks. One family: a 24-point grid, a 1.7 hairline, round caps,
// and a single solid dot as the family signature. They are drawn here rather
// than borrowed because the app switcher is the one place a person sees all
// of Lilt's faces at once, and three different icon sets there read as three
// different apps.
var (
	// iconListen is an open book with the voice rising off its pages.
	iconListen = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M3.8 6.6c2.8-.95 5.5-.95 8.2 0 2.8-.95 5.5-.95 8.2 0v10.9c-2.8-.95-5.5-.95-8.2 0-2.8-.95-5.5-.95-8.2 0z"/><path d="M12 6.6v10.9"/><path d="M7.1 9.7c.95 1.15.95 2.85 0 4"/><path d="M16.9 9.7c-.95 1.15-.95 2.85 0 4"/></svg>`))

	// iconLearn is a seedling: what a word becomes when it is looked after.
	iconLearn = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M12 20.5v-6.3"/><path d="M12 14.2C8.1 14.2 5.7 11.7 5.7 8c4 0 6.3 2.4 6.3 6.2z"/><path d="M12 14.2c3.9 0 6.3-2.5 6.3-6.2-4 0-6.3 2.4-6.3 6.2z"/><circle cx="18.6" cy="5" r="1.15" fill="currentColor" stroke="none"/></svg>`))

	// iconApps is the switcher: four tiles, the last one awake.
	iconApps = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><rect x="3.8" y="3.8" width="7" height="7" rx="2.3"/><rect x="13.2" y="3.8" width="7" height="7" rx="2.3"/><rect x="3.8" y="13.2" width="7" height="7" rx="2.3"/><circle cx="16.7" cy="16.7" r="2.8" fill="currentColor" stroke="none"/></svg>`))

	// iconOffline is a drawer with a download coming down into it: the
	// mark of the page that keeps lessons on this Mac.
	iconOffline = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M4 8.6h16v9.2a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2z"/><path d="M4 8.6 5.6 5.3A2 2 0 0 1 7.4 4.1h9.2a2 2 0 0 1 1.8 1.2L20 8.6"/><path d="M12 11v4.2"/><path d="m10.2 13.4 1.8 1.8 1.8-1.8"/></svg>`))
)
