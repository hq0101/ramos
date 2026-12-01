package credential

import (
	"context"
	"testing"
)

func TestDeleteProfileRemovesCredentialAndKey(t *testing.T) {
	for _, scope := range []string{"session", "system"} {
		t.Run(scope, func(t *testing.T) {
			v, db, keys, _ := fixture(t)
			p := save(t, v, profile(), password(scope, "fixture-only")).Profile
			warning, err := v.Delete(context.Background(), p.ID)
			if err != nil || warning != "" {
				t.Fatal(warning, err)
			}
			list, err := db.List(context.Background())
			if err != nil || len(list) != 0 {
				t.Fatal(list, err)
			}
			if _, err = v.Resolve(context.Background(), p.Input); err == nil {
				t.Fatal("deleted credential still resolves")
			}
			if len(keys.values) != 0 || len(v.memory) != 0 {
				t.Fatal("credential material retained")
			}
		})
	}
}
