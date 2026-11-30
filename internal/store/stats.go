package store

import "app/internal/models"

func (s *Store) TotalsByCategory(userID int, filter Filter) ([]models.CategoryTotal, error) {
	where, args := filter.where()

	args = append([]any{userID}, args...)

	rows, err := s.db.Query(`SELECT COALESCE(c.name, ''), SUM(e.amount)
FROM expenses e
LEFT JOIN categories c ON c.id = e.category_id
WHERE e.user_id = ?`+where+` GROUP BY c.name ORDER BY SUM(e.amount) DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.CategoryTotal
	for rows.Next() {
		var item models.CategoryTotal
		if err := rows.Scan(&item.Name, &item.Total); err != nil {
			return nil, err
		}
		list = append(list, item)
	}

	return list, rows.Err()
}

func (s *Store) TotalsByMonth(userID int, filter Filter) ([]models.MonthTotal, error) {
	where, args := filter.where()

	args = append([]any{userID}, args...)

	rows, err := s.db.Query(`SELECT substr(e.date, 1, 7) AS month, SUM(e.amount)
FROM expenses e
WHERE e.user_id = ?`+where+` GROUP BY month ORDER BY month`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.MonthTotal
	for rows.Next() {
		var item models.MonthTotal
		if err := rows.Scan(&item.Month, &item.Total); err != nil {
			return nil, err
		}
		list = append(list, item)
	}

	return list, rows.Err()
}
