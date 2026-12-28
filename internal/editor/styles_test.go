package editor

import (
	"testing"
)

func TestChannelDNACaptionYPositionAndMigration(t *testing.T) {
	def := DefaultChannelDNA()
	if def.Constants.Captions.YPositionPct != 76 {
		t.Fatalf("expected DefaultChannelDNA YPositionPct=76, got %d", def.Constants.Captions.YPositionPct)
	}

	svc := NewService(t.TempDir(), t.TempDir())
	legacy := DefaultChannelDNA()
	legacy.Constants.Captions.YPositionPct = 62
	if err := svc.SaveStyleProfile(legacy); err != nil {
		t.Fatalf("SaveStyleProfile: %v", err)
	}

	loaded, err := svc.LoadStyleProfile("channel-dna")
	if err != nil {
		t.Fatalf("LoadStyleProfile: %v", err)
	}
	if loaded.Constants.Captions.YPositionPct != 76 {
		t.Fatalf("expected legacy YPositionPct=62 to migrate to 76, got %d", loaded.Constants.Captions.YPositionPct)
	}
}
