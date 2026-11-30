CREATE TABLE IF NOT EXISTS categories (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL UNIQUE
);

INSERT OR IGNORE INTO categories (id, name) VALUES
	(1, 'еда'),
	(2, 'транспорт'),
	(3, 'жильё'),
	(4, 'развлечения'),
	(5, 'здоровье'),
	(6, 'прочее');
