CREATE TABLE loans (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  book_id BIGINT UNSIGNED NOT NULL,
  borrowed_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  due_date DATE NOT NULL,
  returned_at DATETIME NULL,
  status ENUM('borrowed','returned') NOT NULL DEFAULT 'borrowed',
  penalty_days INT UNSIGNED NOT NULL DEFAULT 0,
  active_key VARCHAR(41) GENERATED ALWAYS AS (IF(status = 'borrowed', CONCAT(user_id, ':', book_id), NULL)) STORED,
  PRIMARY KEY (id),
  UNIQUE KEY uq_loans_active (active_key),
  KEY idx_loans_user_status (user_id, status),
  KEY idx_loans_book_status (book_id, status),
  CONSTRAINT fk_loans_user FOREIGN KEY (user_id) REFERENCES users (id),
  CONSTRAINT fk_loans_book FOREIGN KEY (book_id) REFERENCES books (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
