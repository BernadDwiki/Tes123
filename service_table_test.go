package service

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"gitlab.ocbcnisp.com/ocbc/h-lending/squad-digital-lending/ultrons/losbase.git/baselib/dto"
	"gitlab.ocbcnisp.com/ocbc/h-lending/squad-digital-lending/ultrons/losbase.git/bootstrap"
	apvmocks "gitlab.ocbcnisp.com/ocbc/h-lending/squad-digital-lending/ultrons/losbase.git/src/approval/mocks"
	approvalviewmodel "gitlab.ocbcnisp.com/ocbc/h-lending/squad-digital-lending/ultrons/losbase.git/src/approval/viewmodel"
	"gitlab.ocbcnisp.com/ocbc/h-lending/squad-digital-lending/ultrons/losbase.git/src/nonperformingloan/model"
	repomocks "gitlab.ocbcnisp.com/ocbc/h-lending/squad-digital-lending/ultrons/losbase.git/src/nonperformingloan/repository/mocks"
	nplviewmodel "gitlab.ocbcnisp.com/ocbc/h-lending/squad-digital-lending/ultrons/losbase.git/src/nonperformingloan/viewmodel"
)

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func samplePagination() dto.Pagination {
	return dto.Pagination{Page: 1, PageSize: 10}
}

// newTestService builds the service under test with a nil container.
func newTestService(repo *repomocks.NonPerformingLoanRepository, apv *apvmocks.ApprovalService) *NonPerformingLoanServiceImpl {
	return NewNonPerformingLoanService(repo, nil, apv, bootstrap.KafkaProducer{}).
		(*NonPerformingLoanServiceImpl)
}

// anyModel matches any *model.NonPerformingLoanModel argument.
func anyModel() interface{} {
	return mock.AnythingOfType("*model.NonPerformingLoanModel")
}

// anyString matches any string argument.
func anyString() interface{} {
	return mock.AnythingOfType("string")
}

// matchGUID matches a dto.HeaderRequest with the given ApprovalGUID.
func matchGUID(guid string) interface{} {
	return mock.MatchedBy(func(h dto.HeaderRequest) bool {
		return h.ApprovalGUID == guid
	})
}

// anyArgs returns n mock.Anything arguments (for variadic-style mocks like SendApproval).
func anyArgs(n int) []interface{} {
	args := make([]interface{}, n)
	for i := range args {
		args[i] = mock.Anything
	}
	return args
}

// ---------------------------------------------------------------------------
// GetNonPerformingLoans
// ---------------------------------------------------------------------------

func TestNonPerformingLoanService_GetNonPerformingLoans(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name      string
		setupMock func(repo *repomocks.NonPerformingLoanRepository)
		wantLen   int
		wantPage  *dto.PageInfo
		wantErr   bool
	}{
		{
			name: "success - mapping model to viewmodel",
			setupMock: func(repo *repomocks.NonPerformingLoanRepository) {
				items := []model.NonPerformingLoanModel{
					{
						NplId:          "npl-1",
						MinDpd:         1,
						MaxDpd:         10,
						Collectability: 2,
						Notes:          "note",
						VersionNumber:  "v1",
					},
				}
				page := &dto.PageInfo{CurrentPageIndex: 1, RowsPerPage: 10, TotalAvailableItems: 1}
				repo.On("GetNonPerformingLoans", ctx, samplePagination()).
					Return(&items, page, nil).Once()
			},
			wantLen:  1,
			wantPage: &dto.PageInfo{CurrentPageIndex: 1, RowsPerPage: 10, TotalAvailableItems: 1},
			wantErr:  false,
		},
		{
			name: "repo error",
			setupMock: func(repo *repomocks.NonPerformingLoanRepository) {
				repo.On("GetNonPerformingLoans", ctx, samplePagination()).
					Return(nil, nil, errors.New("db error")).Once()
			},
			wantLen:  0,
			wantPage: nil,
			wantErr:  true,
		},
		{
			name: "empty list",
			setupMock: func(repo *repomocks.NonPerformingLoanRepository) {
				var items []model.NonPerformingLoanModel
				page := &dto.PageInfo{CurrentPageIndex: 1, RowsPerPage: 10, TotalAvailableItems: 0}
				repo.On("GetNonPerformingLoans", ctx, samplePagination()).
					Return(&items, page, nil).Once()
			},
			wantLen:  0,
			wantPage: &dto.PageInfo{CurrentPageIndex: 1, RowsPerPage: 10, TotalAvailableItems: 0},
			wantErr:  false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repoMock := repomocks.NewNonPerformingLoanRepository(t)
			tc.setupMock(repoMock)
			var cfg *bootstrap.Container
			svc := NewNonPerformingLoanService(repoMock, cfg, nil, bootstrap.KafkaProducer{})

			got, page, err := svc.GetNonPerformingLoans(ctx, samplePagination())

			if tc.wantErr {
				require.Error(t, err)
				assert.Nil(t, got)
				assert.Nil(t, page)
				repoMock.AssertExpectations(t)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, got)
			assert.Equal(t, tc.wantLen, len(*got))
			assert.Equal(t, tc.wantPage, page)
			repoMock.AssertExpectations(t)
		})
	}
}

// ---------------------------------------------------------------------------
// ValidateNonPerformingLoan
// ---------------------------------------------------------------------------

type msgLevel int

const (
	msgNone    msgLevel = iota // do not assert on returned messages
	msgWarning                 // expect at least a warning message
	msgError                   // expect at least an error message
)

func TestNonPerformingLoanService_ValidateNonPerformingLoan(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name      string
		header    dto.HeaderRequest
		req       *model.NonPerformingLoanModel
		setupMock func(repo *repomocks.NonPerformingLoanRepository, apv *apvmocks.ApprovalService)
		wantErr   bool
		wantMsg   msgLevel
	}{
		{
			name: "min dpd greater than max dpd -> error message",
			req:  &model.NonPerformingLoanModel{NplId: "id1", MinDpd: 20, MaxDpd: 10},
			setupMock: func(repo *repomocks.NonPerformingLoanRepository, apv *apvmocks.ApprovalService) {
				repo.On("ValidateNonPerformingLoan", ctx, "I", anyModel()).Return(nil).Once()
			},
			wantMsg: msgError,
		},
		{
			name: "min dpd negative -> error message",
			req:  &model.NonPerformingLoanModel{NplId: "n1", MinDpd: -5, MaxDpd: 10},
			setupMock: func(repo *repomocks.NonPerformingLoanRepository, apv *apvmocks.ApprovalService) {
				repo.On("ValidateNonPerformingLoan", ctx, "I", anyModel()).Return(nil).Once()
			},
			wantMsg: msgError,
		},
		{
			name: "npl id empty -> error message",
			req:  &model.NonPerformingLoanModel{NplId: "", MinDpd: 0, MaxDpd: 1},
			setupMock: func(repo *repomocks.NonPerformingLoanRepository, apv *apvmocks.ApprovalService) {
				repo.On("ValidateNonPerformingLoan", ctx, "I", anyModel()).Return(nil).Once()
			},
			wantMsg: msgError,
		},
		{
			name:   "repo validate error -> error + error message",
			header: dto.HeaderRequest{ApprovalGUID: ""},
			req:    &model.NonPerformingLoanModel{NplId: "x", MinDpd: 0, MaxDpd: 1},
			setupMock: func(repo *repomocks.NonPerformingLoanRepository, apv *apvmocks.ApprovalService) {
				repo.On("ValidateNonPerformingLoan", ctx, "I", anyModel()).
					Return(errors.New("repo validate failed")).Once()
			},
			wantErr: true,
			wantMsg: msgError,
		},
		{
			name:   "approval validate returns error -> error",
			header: dto.HeaderRequest{ApprovalGUID: "appr-bad"},
			req:    &model.NonPerformingLoanModel{NplId: "n1", MinDpd: 0, MaxDpd: 1},
			setupMock: func(repo *repomocks.NonPerformingLoanRepository, apv *apvmocks.ApprovalService) {
				repo.On("ValidateNonPerformingLoan", ctx, "I", anyModel()).Return(nil).Once()
				apv.On("ValidateApproval", mock.Anything, matchGUID("appr-bad"), "appr-bad").
					Return((*dto.ServiceDto)(nil), errors.New("apv failure")).Once()
			},
			wantErr: true,
			wantMsg: msgNone,
		},
		{
			name:   "approval guid present -> approval returns warning messages",
			header: dto.HeaderRequest{ApprovalGUID: "appr-warn"},
			req:    &model.NonPerformingLoanModel{NplId: "n2", MinDpd: 1, MaxDpd: 2},
			setupMock: func(repo *repomocks.NonPerformingLoanRepository, apv *apvmocks.ApprovalService) {
				repo.On("ValidateNonPerformingLoan", ctx, "I", anyModel()).Return(nil).Once()

				apvRet := &dto.ServiceDto{}
				apvRet.AddMessage(dto.ServiceMessage{SvcMessageType: dto.Warning, Description: "approval warning"})
				apv.On("ValidateApproval", mock.Anything, matchGUID("appr-warn"), "appr-warn").
					Return(apvRet, nil).Once()
			},
			wantMsg: msgWarning,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repoMock := repomocks.NewNonPerformingLoanRepository(t)
			apvMock := apvmocks.NewApprovalService(t)
			tc.setupMock(repoMock, apvMock)

			svc := newTestService(repoMock, apvMock)

			msgs, err := svc.ValidateNonPerformingLoan(ctx, tc.header, "I", tc.req)

			if tc.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}

			switch tc.wantMsg {
			case msgError:
				require.NotNil(t, msgs)
				if msgs.GetMaxSvcMessageType() < dto.Error {
					t.Fatalf("expected at least error messages from validation")
				}
			case msgWarning:
				require.NotNil(t, msgs)
				if msgs.GetMaxSvcMessageType() < dto.Warning {
					t.Fatalf("expected at least warning messages from validation")
				}
			}

			repoMock.AssertExpectations(t)
			apvMock.AssertExpectations(t)
		})
	}
}

// ---------------------------------------------------------------------------
// SetNonPerformingLoan
// ---------------------------------------------------------------------------

func TestNonPerformingLoanService_SetNonPerformingLoan(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name         string
		header       dto.HeaderRequest
		action       string
		reqVM        *nplviewmodel.NonPerformingLoanViewModel
		setupMock    func(repo *repomocks.NonPerformingLoanRepository, apv *apvmocks.ApprovalService)
		wantErr      bool
		skipDtoCheck bool // true: do not assert svcDto is non-nil
	}{
		// ----- insert flow -----
		{
			name:   "insert without approval - exit early",
			header: dto.HeaderRequest{ApprovalGUID: "appr-1", ONUserNIK: "user1", ONSpvNIK: "spv1"},
			action: "I",
			reqVM: &nplviewmodel.NonPerformingLoanViewModel{
				NplId: "", MinDpd: 1, MaxDpd: 10, Collectability: 3, Notes: "note",
			},
			setupMock: func(repo *repomocks.NonPerformingLoanRepository, apv *apvmocks.ApprovalService) {
				repo.On("ValidateNonPerformingLoan", ctx, "I", anyModel()).
					Return(errors.New("validation error")).Once()
			},
			wantErr:      true,
			skipDtoCheck: true,
		},
		{
			name:   "insert need-approval - exit early",
			header: dto.HeaderRequest{ApprovalGUID: "", ONUserNIK: "user2", ONSpvNIK: "spv2"},
			action: "I",
			reqVM: &nplviewmodel.NonPerformingLoanViewModel{
				NplId: "", MinDpd: 1, MaxDpd: 10, Collectability: 3, Notes: "note",
			},
			setupMock: func(repo *repomocks.NonPerformingLoanRepository, apv *apvmocks.ApprovalService) {
				repo.On("ValidateNonPerformingLoan", ctx, "I", anyModel()).
					Return(errors.New("validation error")).Once()
			},
			wantErr:      true,
			skipDtoCheck: true,
		},
		{
			name:   "insert: validation produces error message -> validation exception",
			header: dto.HeaderRequest{ApprovalGUID: ""},
			action: "I",
			reqVM: &nplviewmodel.NonPerformingLoanViewModel{
				NplId: "", MinDpd: 10, MaxDpd: 5, Notes: "note",
			},
			setupMock: func(repo *repomocks.NonPerformingLoanRepository, apv *apvmocks.ApprovalService) {
				repo.On("ValidateNonPerformingLoan", ctx, "I", anyModel()).Return(nil).Once()
			},
			wantErr: true,
		},
		{
			name:   "insert: validation OK then repo SetNonPerformingLoan error (stop before producer)",
			header: dto.HeaderRequest{ApprovalGUID: "appr-ok"},
			action: "I",
			reqVM: &nplviewmodel.NonPerformingLoanViewModel{
				NplId: "", MinDpd: 1, MaxDpd: 10, Collectability: 3, Notes: "note",
			},
			setupMock: func(repo *repomocks.NonPerformingLoanRepository, apv *apvmocks.ApprovalService) {
				repo.On("ValidateNonPerformingLoan", ctx, "I", anyModel()).Return(nil).Once()
				apv.On("ValidateApproval", mock.Anything, matchGUID("appr-ok"), "appr-ok").
					Return(&dto.ServiceDto{}, nil).Once()
				repo.On("SetNonPerformingLoan", ctx, "I", anyModel()).
					Return(errors.New("db write error")).Once()
			},
			wantErr: true,
		},
		{
			name:   "insert: SendApproval returns error -> service returns error",
			header: dto.HeaderRequest{ApprovalGUID: ""},
			action: "I",
			reqVM: &nplviewmodel.NonPerformingLoanViewModel{
				NplId: "", MinDpd: 1, MaxDpd: 10, Collectability: 3, Notes: "note",
			},
			setupMock: func(repo *repomocks.NonPerformingLoanRepository, apv *apvmocks.ApprovalService) {
				repo.On("ValidateNonPerformingLoan", ctx, "I", anyModel()).Return(nil).Once()
				apv.On("SendApproval", anyArgs(11)...).
					Return((*approvalviewmodel.ApprovalObjectRsDetailViewModel)(nil), dto.ServiceDto{}, errors.New("apv send failed")).
					Once()
			},
			wantErr: true,
		},
		{
			name:   "insert: set OK then get-after returns error",
			header: dto.HeaderRequest{ApprovalGUID: "appr-ok"},
			action: "I",
			reqVM: &nplviewmodel.NonPerformingLoanViewModel{
				NplId: "", MinDpd: 1, MaxDpd: 2, Collectability: 1, Notes: "note",
			},
			setupMock: func(repo *repomocks.NonPerformingLoanRepository, apv *apvmocks.ApprovalService) {
				repo.On("ValidateNonPerformingLoan", ctx, "I", anyModel()).Return(nil).Once()
				apv.On("ValidateApproval", mock.Anything, matchGUID("appr-ok"), "appr-ok").
					Return(&dto.ServiceDto{}, nil).Once()
				repo.On("SetNonPerformingLoan", ctx, "I", anyModel()).Return(nil).Once()
				repo.On("GetNonPerformingLoan", ctx, anyString()).
					Return((*model.NonPerformingLoanModel)(nil), errors.New("after read error")).Once()
			},
			wantErr: true,
		},
		{
			name:   "insert: set OK then get-after returns nil -> not found",
			header: dto.HeaderRequest{ApprovalGUID: "appr-ok"},
			action: "I",
			reqVM: &nplviewmodel.NonPerformingLoanViewModel{
				NplId: "", MinDpd: 1, MaxDpd: 10, Collectability: 1, Notes: "note",
			},
			setupMock: func(repo *repomocks.NonPerformingLoanRepository, apv *apvmocks.ApprovalService) {
				repo.On("ValidateNonPerformingLoan", ctx, "I", anyModel()).Return(nil).Once()
				apv.On("ValidateApproval", mock.Anything, matchGUID("appr-ok"), "appr-ok").
					Return(&dto.ServiceDto{}, nil).Once()
				repo.On("SetNonPerformingLoan", ctx, "I", anyModel()).Return(nil).Once()
				repo.On("GetNonPerformingLoan", ctx, anyString()).
					Return((*model.NonPerformingLoanModel)(nil), nil).Once()
			},
			wantErr: true,
		},
		{
			name:   "insert: set OK then get-after returns nil -> not found (any approval matcher)",
			header: dto.HeaderRequest{ApprovalGUID: "appr-1"},
			action: "I",
			reqVM: &nplviewmodel.NonPerformingLoanViewModel{
				NplId: "", MinDpd: 1, MaxDpd: 2, Notes: "n",
			},
			setupMock: func(repo *repomocks.NonPerformingLoanRepository, apv *apvmocks.ApprovalService) {
				repo.On("ValidateNonPerformingLoan", ctx, "I", anyModel()).Return(nil).Once()
				apv.On("ValidateApproval", mock.Anything, mock.Anything, mock.Anything).
					Return(&dto.ServiceDto{}, nil).Once()
				repo.On("SetNonPerformingLoan", ctx, "I", anyModel()).Return(nil).Once()
				repo.On("GetNonPerformingLoan", ctx, anyString()).
					Return((*model.NonPerformingLoanModel)(nil), nil).Once()
			},
			wantErr: true,
		},

		// ----- update flow -----
		{
			name:   "update: before get returns error",
			header: dto.HeaderRequest{},
			action: "U",
			reqVM:  &nplviewmodel.NonPerformingLoanViewModel{NplId: "id-before"},
			setupMock: func(repo *repomocks.NonPerformingLoanRepository, apv *apvmocks.ApprovalService) {
				repo.On("GetNonPerformingLoan", ctx, anyString()).
					Return((*model.NonPerformingLoanModel)(nil), errors.New("get before error")).Once()
			},
			wantErr: true,
		},
		{
			name:   "update: before not found -> NotFound error",
			header: dto.HeaderRequest{ApprovalGUID: "appr-x"},
			action: "U",
			reqVM:  &nplviewmodel.NonPerformingLoanViewModel{NplId: "some-id"},
			setupMock: func(repo *repomocks.NonPerformingLoanRepository, apv *apvmocks.ApprovalService) {
				repo.On("GetNonPerformingLoan", ctx, anyString()).
					Return((*model.NonPerformingLoanModel)(nil), nil).Once()
			},
			wantErr: true,
		},
		{
			name:   "update: need approval -> no produce, no error",
			header: dto.HeaderRequest{},
			action: "U",
			reqVM:  &nplviewmodel.NonPerformingLoanViewModel{NplId: "before-id"},
			setupMock: func(repo *repomocks.NonPerformingLoanRepository, apv *apvmocks.ApprovalService) {
				repo.On("GetNonPerformingLoan", ctx, anyString()).
					Return(&model.NonPerformingLoanModel{NplId: "before-id"}, nil).Once()
				repo.On("ValidateNonPerformingLoan", ctx, "U", anyModel()).Return(nil).Once()

				apvObj := &approvalviewmodel.ApprovalObjectRsDetailViewModel{}

				apvSvcDto := dto.ServiceDto{}
				apvSvcDto.AddMessage(dto.ServiceMessage{SvcMessageType: dto.NeedApproval, Description: "Need Approval"})

				apv.On("SendApproval", anyArgs(11)...).
					Return(apvObj, apvSvcDto, nil).Once()
			},
			wantErr: false,
		},

		// ----- delete flow -----
		{
			name:   "delete: before nil -> not found",
			header: dto.HeaderRequest{},
			action: "D",
			reqVM:  &nplviewmodel.NonPerformingLoanViewModel{NplId: "missing-del"},
			setupMock: func(repo *repomocks.NonPerformingLoanRepository, apv *apvmocks.ApprovalService) {
				repo.On("GetNonPerformingLoan", ctx, anyString()).
					Return((*model.NonPerformingLoanModel)(nil), nil).Once()
			},
			wantErr: true,
		},
		{
			name:   "delete: before found then repo.SetNonPerformingLoan error -> stop before produce",
			header: dto.HeaderRequest{ApprovalGUID: "appr-d"},
			action: "D",
			reqVM:  &nplviewmodel.NonPerformingLoanViewModel{NplId: "del-1"},
			setupMock: func(repo *repomocks.NonPerformingLoanRepository, apv *apvmocks.ApprovalService) {
				repo.On("GetNonPerformingLoan", ctx, anyString()).
					Return(&model.NonPerformingLoanModel{NplId: "del-1"}, nil).Once()
				repo.On("ValidateNonPerformingLoan", ctx, "D", anyModel()).Return(nil).Once()
				apv.On("ValidateApproval", mock.Anything, matchGUID("appr-d"), "appr-d").
					Return(&dto.ServiceDto{}, nil).Once()
				repo.On("SetNonPerformingLoan", ctx, "D", anyModel()).
					Return(errors.New("db delete error")).Once()
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repoMock := repomocks.NewNonPerformingLoanRepository(t)
			apvMock := apvmocks.NewApprovalService(t)
			tc.setupMock(repoMock, apvMock)

			svc := newTestService(repoMock, apvMock)

			_, svcDto, err := svc.SetNonPerformingLoan(ctx, tc.header, tc.action, tc.reqVM)

			if tc.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			if !tc.skipDtoCheck {
				require.NotNil(t, svcDto)
			}

			repoMock.AssertExpectations(t)
			apvMock.AssertExpectations(t)
		})
	}
}
