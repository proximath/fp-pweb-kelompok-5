package books

import "context"

func (s *Service) Detail(ctx context.Context, id, uid uint64) (Detail, error) {
	d, e := s.book(ctx, id)
	if e != nil {
		return d, e
	}
	if s.HasReviews {
		e = s.DB.QueryRowContext(ctx, `SELECT AVG(rating),COUNT(*),MAX(IF(user_id=?,id,NULL)) FROM reviews WHERE book_id=?`, uid, id).Scan(&d.Rating.Average, &d.Rating.Count, &d.Me.Review)
		if e != nil {
			return d, e
		}
		e = s.DB.QueryRowContext(ctx, `SELECT COUNT(*)>0,MAX(IF(status='borrowed',id,NULL)) FROM loans WHERE user_id=? AND book_id=?`, uid, id).Scan(&d.Me.Borrowed, &d.Me.Loan)
		if e != nil {
			return d, e
		}
	}
	if s.HasReadingList {
		e = s.DB.QueryRowContext(ctx, `SELECT MAX(status) FROM reading_list_items WHERE user_id=? AND book_id=?`, uid, id).Scan(&d.Me.Status)
		if e != nil {
			return d, e
		}
	}
	if s.Borrow != nil {
		d.Me.Check, e = s.Borrow(ctx, uid, id)
	}
	return d, e
}
