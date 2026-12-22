package market

import "net/http"

type homeFeature struct {
	Icon   string `json:"icon"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
}

func (s *Server) features(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.db.QueryContext(r.Context(), "SELECT icon,title,detail FROM home_features ORDER BY position")
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []homeFeature{}
	for rows.Next() {
		var v homeFeature
		if err := rows.Scan(&v.Icon, &v.Title, &v.Detail); err != nil {
			return err
		}
		items = append(items, v)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, items)
	return nil
}
