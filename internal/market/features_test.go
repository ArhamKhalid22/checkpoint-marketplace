package market

import "testing"

func TestIndependentFeatureContent(t *testing.T) {
	f := setup(t)
	if _, err := f.server.db.Exec("UPDATE home_features SET title='Edited by test',position=0 WHERE icon='delivery'"); err != nil {
		t.Fatal(err)
	}
	var got []homeFeature
	f.send(buyer(t), "GET", "/api/home/features", nil, "").want(t, 200, &got)
	if len(got) != 3 || got[0].Title != "Edited by test" || got[0].Icon != "delivery" {
		t.Fatalf("unexpected block %+v", got)
	}
}
