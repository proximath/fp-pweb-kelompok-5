package loan

import (
	"fmt"
	"net/http"
	"time"

	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/auth"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/httpx"
	"github.com/proximath/fp-pweb-kelompok-5/backend/internal/web"
)

func (l Loan) DueLabel() string {
	switch {
	case l.Overdue:
		return Days(l.DaysOverdue) + " overdue"
	case l.DueIn == 0:
		return "Due today"
	case l.DueIn == 1:
		return "Due tomorrow"
	default:
		return fmt.Sprintf("Due in %d days", l.DueIn)
	}
}

func (l Loan) DaysLate() int {
	return l.PenaltyDays / PenaltyPerDay
}

type Notice struct {
	Title string
	Text  string
}

type MyLoansView struct {
	History       bool
	Active        []Loan
	Returned      []Loan
	Max           int
	Bars          []bool
	OverdueCount  int
	CanBorrow     string
	CanBorrowNow  bool
	Notice        *Notice
	PenaltyPerDay int
}

func (s *Service) RegisterPages(m *http.ServeMux, renderer *web.Renderer) {
	m.Handle("GET /loans", s.Auth.Page(httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		viewer := auth.Current(r.Context())
		loans, err := s.Mine(r.Context(), viewer.ID, "")
		if err != nil {
			return err
		}
		view := myLoans(loans, viewer.Blocked, time.Now())
		view.History = r.URL.Query().Get("tab") == "history"
		renderer.Render(w, http.StatusOK, "my_loans", web.Page{
			Title:  "My loans",
			Active: "loans",
			Viewer: &web.Viewer{Name: viewer.Name, Role: viewer.Role},
			Data:   view,
		})
		return nil
	})))
}

func myLoans(loans []Loan, blocked *time.Time, now time.Time) MyLoansView {
	v := MyLoansView{Max: MaxActive, Active: []Loan{}, Returned: []Loan{}, PenaltyPerDay: PenaltyPerDay}
	var oldest *Loan
	for i, l := range loans {
		if l.Status != "borrowed" {
			v.Returned = append(v.Returned, l)
			continue
		}
		v.Active = append(v.Active, l)
		if l.Overdue {
			v.OverdueCount++
			if oldest == nil || l.DaysOverdue > oldest.DaysOverdue {
				oldest = &loans[i]
			}
		}
	}
	for i := 0; i < MaxActive; i++ {
		v.Bars = append(v.Bars, i < len(v.Active))
	}

	paused := blocked != nil && blocked.After(now)
	switch {
	case oldest != nil:
		v.CanBorrow = "After you return it"
		v.Notice = &Notice{
			Title: "Borrowing is paused",
			Text: fmt.Sprintf("“%s” is %s overdue. Return it to borrow again. Each late day adds %s of pause.",
				oldest.Book.Title, Days(oldest.DaysOverdue), Days(PenaltyPerDay)),
		}
	case paused:
		v.CanBorrow = "After " + blocked.Format("2 Jan")
		v.Notice = &Notice{
			Title: "Borrowing is paused",
			Text:  "You returned a book late, so you can borrow again after " + blocked.Format("2 Jan 2006") + ".",
		}
	case len(v.Active) >= MaxActive:
		v.CanBorrow = "After you return one"
	default:
		v.CanBorrow = "Now"
		v.CanBorrowNow = true
	}
	return v
}
