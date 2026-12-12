package sec

import "testing"

func TestRDPInfoSetWallpaperEnabled(t *testing.T) {
	info := NewRDPInfo()
	otherFlags := info.ExtendedInfo.PerformanceFlags &^ PERF_DISABLE_WALLPAPER
	if info.ExtendedInfo.PerformanceFlags&PERF_DISABLE_WALLPAPER == 0 {
		t.Fatal("wallpaper should be disabled by default")
	}

	info.SetWallpaperEnabled(true)
	if info.ExtendedInfo.PerformanceFlags&PERF_DISABLE_WALLPAPER != 0 {
		t.Fatal("SetWallpaperEnabled(true) left PERF_DISABLE_WALLPAPER enabled")
	}
	if got := info.ExtendedInfo.PerformanceFlags; got != otherFlags {
		t.Fatalf("SetWallpaperEnabled(true) changed unrelated flags: got %#x, want %#x", got, otherFlags)
	}

	info.SetWallpaperEnabled(false)
	if info.ExtendedInfo.PerformanceFlags&PERF_DISABLE_WALLPAPER == 0 {
		t.Fatal("SetWallpaperEnabled(false) did not restore PERF_DISABLE_WALLPAPER")
	}
}
