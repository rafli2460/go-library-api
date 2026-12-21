CREATE TABLE loans (
    id          BIGINT   NOT NULL AUTO_INCREMENT PRIMARY KEY,
    user_id     BIGINT   NOT NULL,
    book_id     BIGINT   NOT NULL,
    borrowed_at DATETIME NOT NULL,
    due_at      DATETIME NOT NULL,
    returned_at DATETIME NULL,
    fine        INT      NOT NULL DEFAULT 0 CHECK (fine >= 0),
    INDEX idx_loans_user_returned (user_id, returned_at),
    CONSTRAINT fk_loans_user FOREIGN KEY (user_id) REFERENCES users (id),
    CONSTRAINT fk_loans_book FOREIGN KEY (book_id) REFERENCES books (id)
);
