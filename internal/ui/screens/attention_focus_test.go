package screens

import "testing"

// TestServicesFocusAttentionLandsOnFailedUnits pins the jump target for
// failed units: the attention sort is restored, the filter is cleared,
// and the first failed unit is selected.
func TestServicesFocusAttentionLandsOnFailedUnits(t *testing.T) {
	s := newServicesScreen(t, &fakeLister{units: unitFixture}, &fakeManager{})
	s.sortKey = unitSortName
	s.desc = true
	s.filtering = true
	s.filter.SetValue("nginx")
	s.reapply()

	s.FocusAttention(AttentionFailedUnits)

	if s.sortKey != unitSortActive || s.desc {
		t.Errorf("sort = %v desc=%v, want the attention sort ascending", s.sortKey, s.desc)
	}
	if s.filtering || s.filter.Value() != "" {
		t.Errorf("filter = %q open=%v, want cleared", s.filter.Value(), s.filtering)
	}
	if len(s.view) == 0 || s.view[0].Name != "mysql.service" {
		t.Fatalf("view starts at %+v, want the failed mysql.service first", s.view)
	}
	if cursor := s.table.Cursor(); cursor != 0 || s.view[cursor].Name != "mysql.service" {
		t.Errorf("cursor = %d on %q, want mysql.service", cursor, s.view[cursor].Name)
	}
}

// TestStorageFocusAttentionLandsOnFilesystemsByUse pins the jump target
// for filesystems: the filesystem view comes back, Use% sorts descending,
// the filter clears and the fullest mount is selected.
func TestStorageFocusAttentionLandsOnFilesystemsByUse(t *testing.T) {
	s := newStorageScreen(t, &fakeStorageLister{filesystems: fsFixture, disks: diskFixture})
	s.toggleView() // move away from the default filesystem view
	s.applyFsSort(fsSortMount)
	s.filtering = true
	s.filter.SetValue("/home")
	s.reapply()

	s.FocusAttention(AttentionFilesystems)

	if s.view != storageFilesystems {
		t.Errorf("view = %v, want filesystems", s.view)
	}
	if s.fsSort != fsSortUse || !s.fsDesc {
		t.Errorf("sort = %v desc=%v, want use%% descending", s.fsSort, s.fsDesc)
	}
	if s.filtering || s.filter.Value() != "" {
		t.Errorf("filter = %q open=%v, want cleared", s.filter.Value(), s.filtering)
	}
	if len(s.fsView) == 0 || s.fsView[0].Mount != "/boot" {
		t.Fatalf("view starts at %+v, want the fullest /boot first", s.fsView)
	}
	if cursor := s.table.Cursor(); cursor != 0 {
		t.Errorf("cursor = %d, want 0", cursor)
	}
}

// TestAccessFocusAttentionLandsOnAttempts pins the jump target for failed
// SSH attempts: the attempts view comes back and its first row is
// selected.
func TestAccessFocusAttentionLandsOnAttempts(t *testing.T) {
	s := newAccessScreen(t, &fakeSessionLister{sessions: sessionsFixture}, &fakeAttemptLister{attempts: attemptsFixture})
	if s.view != accessSessions {
		t.Fatalf("setup view = %v, want sessions", s.view)
	}
	s.table.SetCursor(2)

	s.FocusAttention(AttentionSSHAttempts)

	if s.view != accessAttempts {
		t.Errorf("view = %v, want attempts", s.view)
	}
	if cursor := s.table.Cursor(); cursor != 0 {
		t.Errorf("cursor = %d, want 0", cursor)
	}
}

// TestFocusAttentionIgnoresForeignCategories pins the no-op path: a
// screen only reacts to the category it owns.
func TestFocusAttentionIgnoresForeignCategories(t *testing.T) {
	servicesScreen := newServicesScreen(t, &fakeLister{units: unitFixture}, &fakeManager{})
	servicesScreen.sortKey = unitSortName
	servicesScreen.filter.SetValue("nginx")
	servicesScreen.reapply()
	servicesScreen.FocusAttention(AttentionFilesystems)
	if servicesScreen.sortKey != unitSortName || servicesScreen.filter.Value() != "nginx" {
		t.Error("Services must ignore a filesystems attention focus")
	}

	storageScreen := newStorageScreen(t, &fakeStorageLister{filesystems: fsFixture, disks: diskFixture})
	storageScreen.toggleView()
	storageScreen.FocusAttention(AttentionSSHAttempts)
	if storageScreen.view != storageDisks {
		t.Error("Storage must ignore an SSH attention focus")
	}

	accessScreen := newAccessScreen(t, &fakeSessionLister{sessions: sessionsFixture}, &fakeAttemptLister{attempts: attemptsFixture})
	accessScreen.FocusAttention(AttentionFailedUnits)
	if accessScreen.view != accessSessions {
		t.Error("Users must ignore a failed-units attention focus")
	}
}
