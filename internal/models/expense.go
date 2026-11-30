package models

type Expense struct {
	ID          int
	Amount      float64
	Description string
	Date        string
	CategoryID  int
	Category    string
	UserID      int
}
