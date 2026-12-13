package service

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"gitlab.ocbcnisp.com/ocbc/h-lending/squad-digital-lending/ultrons/losbase.git/baselib/dto"
	"gitlab.ocbcnisp.com/ocbc/h-lending/squad-digital-lending/ultrons/losbase.git/bootstrap"
	apvmocks "gitlab.ocbcnisp.com/ocbc/h-lending/squad-digital-lending/ultrons/losbase.git/src/approval/mocks"
	approvalviewmodel "gitlab.ocbcnisp.com/ocbc/h-lending/squad-digital-lending/ultrons/losbase.git/src/approval/viewmodel"
	"gitlab.ocbcnisp.com/ocbc/h-lending/squad-digital-lending/ultrons/losbase.git/src/nonperformingloan/model"
	repomocks "gitlab.ocbcnisp.com/ocbc/h-lending/squad-digital-lending/ultrons/losbase.git/src/nonperformingloan/repository/mocks"
	nplviewmodel "gitlab.ocbcnisp.com/ocbc/h-lending/squad-digital-lending/ultrons/losbase.git/src/nonperformingloan/viewmodel"

	"github.com/stretchr/testify/assert"
)

func samplePagination() dto.Pagination {
	return dto.Pagination{Page: 1, PageSize: 10}
}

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

func TestNonPerformingLoanService_ValidateNonPerformingLoan(t *testing.T) {
	ctx := context.Background()
	repoMock := repomocks.NewNonPerformingLoanRepository(t)
	apvMock := apvmocks.NewApprovalService(t)

	req1 := &model.NonPerformingLoanModel{NplId: "id1", MinDpd: 20, MaxDpd: 10}
	repoMock.On("ValidateNonPerformingLoan", ctx, "I", mock.AnythingOfType("*model.NonPerformingLoanModel")).
		Return(nil).Once()
	svc := NewNonPerformingLoanService(repoMock, nil, apvMock, bootstrap.KafkaProducer{}).
		(*NonPerformingLoanServiceImpl)
	msg1, err1 := svc.ValidateNonPerformingLoan(ctx, dto.HeaderRequest{}, "I", req1)
	require.NoError(t, err1)
	require.NotNil(t, msg1)
	if msg1.GetMaxSvcMessageType() < dto.Error {
		t.Fatalf("expected validation error for min>max")
	}
	repoMock.AssertExpectations(t)

	repoMock = repomocks.NewNonPerformingLoanRepository(t)
	apvMock = apvmocks.NewApprovalService(t)
	req2 := &model.NonPerformingLoanModel{NplId: "id2", MinDpd: -1, MaxDpd: 10}
	repoMock.On("ValidateNonPerformingLoan", ctx, "I", mock.AnythingOfType("*model.NonPerformingLoanModel")).
		Return(nil).Once()
	svc = NewNonPerformingLoanService(repoMock, nil, apvMock, bootstrap.KafkaProducer{}).
		(*NonPerformingLoanServiceImpl)
	msg2, err2 := svc.ValidateNonPerformingLoan(ctx, dto.HeaderRequest{}, "I", req2)
	require.NoError(t, err2)
	require.NotNil(t, msg2)
	if msg2.GetMaxSvcMessageType() < dto.Error {
		t.Fatalf("expected validation error for negative dpd")
	}
	repoMock.AssertExpectations(t)
}

func TestNonPerformingLoanService_SetNonPerformingLoan_InsertFlow(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name      string
		header    dto.HeaderRequest
		action    string
		setupMock func(repo *repomocks.NonPerformingLoanRepository, apv *apvmocks.ApprovalService)
		wantErr   bool
	}{
		{
			name:   "insert without approval - exit early",
			header: dto.HeaderRequest{ApprovalGUID: "appr-1", ONUserNIK: "user1", ONSpvNIK: "spv1"},
			action: "I",
			setupMock: func(repo *repomocks.NonPerformingLoanRepository, apv *apvmocks.ApprovalService) {
				repo.On("ValidateNonPerformingLoan", ctx, "I", mock.AnythingOfType("*model.NonPerformingLoanModel")).
					Return(errors.New("validation error")).Once()
			},
			wantErr: true,
		},
		{
			name:   "insert need-approval - exit early",
			header: dto.HeaderRequest{ApprovalGUID: "", ONUserNIK: "user2", ONSpvNIK: "spv2"},
			action: "I",
			setupMock: func(repo *repomocks.NonPerformingLoanRepository, apv *apvmocks.ApprovalService) {
				repo.On("ValidateNonPerformingLoan", ctx, "I", mock.AnythingOfType("*model.NonPerformingLoanModel")).
					Return(errors.New("validation error")).Once()
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repoMock := repomocks.NewNonPerformingLoanRepository(t)
			apvMock := apvmocks.NewApprovalService(t)

			tc.setupMock(repoMock, apvMock)

			var cfg *bootstrap.Container
			svc := NewNonPerformingLoanService(repoMock, cfg, apvMock, bootstrap.KafkaProducer{}).
				(*NonPerformingLoanServiceImpl)

			reqVM := &nplviewmodel.NonPerformingLoanViewModel{
				NplId:          "",
				MinDpd:         1,
				MaxDpd:         10,
				Collectability: 3,
				Notes:          "note",
			}

			_, svcDto, err := svc.SetNonPerformingLoan(ctx, tc.header, tc.action, reqVM)
			if tc.wantErr {
				require.Error(t, err)
				_ = svcDto
				repoMock.AssertExpectations(t)
				apvMock.AssertExpectations(t)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, svcDto)
			repoMock.AssertExpectations(t)
			apvMock.AssertExpectations(t)
		})
	}
}

func TestNonPerformingLoanService_SetNonPerformingLoan_MoreCases(t *testing.T) {
	ctx := context.Background()

	t.Run("validation OK then repo SetNonPerformingLoan error (stop before producer)", func(t *testing.T) {
		repoMock := repomocks.NewNonPerformingLoanRepository(t)
		apvMock := apvmocks.NewApprovalService(t)

		repoMock.On("ValidateNonPerformingLoan", ctx, "I", mock.AnythingOfType("*model.NonPerformingLoanModel")).
			Return(nil).Once()

		apvMock.On("ValidateApproval", mock.Anything, mock.MatchedBy(func(h dto.HeaderRequest) bool {
			return h.ApprovalGUID == "appr-ok"
		}), "appr-ok").Return(&dto.ServiceDto{}, nil).Once()

		repoMock.On("SetNonPerformingLoan", ctx, "I", mock.AnythingOfType("*model.NonPerformingLoanModel")).
			Return(errors.New("db write error")).Once()

		var cfg *bootstrap.Container
		svc := NewNonPerformingLoanService(repoMock, cfg, apvMock, bootstrap.KafkaProducer{}).
			(*NonPerformingLoanServiceImpl)

		reqVM := &nplviewmodel.NonPerformingLoanViewModel{NplId: "", MinDpd: 1, MaxDpd: 10, Collectability: 3,
			Notes: "note"}
		_, svcDto, err := svc.SetNonPerformingLoan(ctx, dto.HeaderRequest{ApprovalGUID: "appr-ok"}, "I", reqVM)
		require.Error(t, err)
		require.NotNil(t, svcDto)
		repoMock.AssertExpectations(t)
		apvMock.AssertExpectations(t)
	})

	t.Run("SendApproval returns error -> service returns error", func(t *testing.T) {
		repoMock := repomocks.NewNonPerformingLoanRepository(t)
		apvMock := apvmocks.NewApprovalService(t)

		repoMock.On("ValidateNonPerformingLoan", ctx, "I", mock.AnythingOfType("*model.NonPerformingLoanModel")).
			Return(nil).Once()

		apvMock.On("SendApproval",
			mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
			mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
		).Return((*approvalviewmodel.ApprovalObjectRsDetailViewModel)(nil), dto.ServiceDto{}, errors.New("apv send failed")).Once()

		var cfg *bootstrap.Container
		svc := NewNonPerformingLoanService(repoMock, cfg, apvMock, bootstrap.KafkaProducer{}).
			(*NonPerformingLoanServiceImpl)

		reqVM := &nplviewmodel.NonPerformingLoanViewModel{NplId: "", MinDpd: 1, MaxDpd: 10, Collectability: 3,
			Notes: "note"}
		_, svcDto, err := svc.SetNonPerformingLoan(ctx, dto.HeaderRequest{ApprovalGUID: ""}, "I", reqVM)
		require.Error(t, err)
		require.NotNil(t, svcDto)
		repoMock.AssertExpectations(t)
		apvMock.AssertExpectations(t)
	})

	t.Run("Update action: before not found -> NotFound error", func(t *testing.T) {
		repoMock := repomocks.NewNonPerformingLoanRepository(t)
		apvMock := apvmocks.NewApprovalService(t)

		repoMock.On("GetNonPerformingLoan", ctx, mock.AnythingOfType("string")).
			Return((*model.NonPerformingLoanModel)(nil), nil).Once()

		var cfg *bootstrap.Container
		svc := NewNonPerformingLoanService(repoMock, cfg, apvMock, bootstrap.KafkaProducer{}).
			(*NonPerformingLoanServiceImpl)

		reqVM := &nplviewmodel.NonPerformingLoanViewModel{NplId: "some-id"}
		_, svcDto, err := svc.SetNonPerformingLoan(ctx, dto.HeaderRequest{ApprovalGUID: "appr-x"}, "U", reqVM)
		require.Error(t, err)
		require.NotNil(t, svcDto)
		repoMock.AssertExpectations(t)
	})

	t.Run("Delete action: before found then repo.SetNonPerformingLoan error -> stop before produce", func(t *testing.T) {
		repoMock := repomocks.NewNonPerformingLoanRepository(t)
		apvMock := apvmocks.NewApprovalService(t)

		repoMock.On("GetNonPerformingLoan", ctx, mock.AnythingOfType("string")).
			Return(&model.NonPerformingLoanModel{NplId: "del-1"}, nil).Once()

		repoMock.On("ValidateNonPerformingLoan", ctx, "D", mock.AnythingOfType("*model.NonPerformingLoanModel")).
			Return(nil).Once()

		apvMock.On("ValidateApproval", mock.Anything, mock.MatchedBy(func(h dto.HeaderRequest) bool {
			return h.ApprovalGUID == "appr-d"
		}), "appr-d").Return(&dto.ServiceDto{}, nil).Once()

		repoMock.On("SetNonPerformingLoan", ctx, "D", mock.AnythingOfType("*model.NonPerformingLoanModel")).
			Return(errors.New("db delete error")).Once()

		var cfg *bootstrap.Container
		svc := NewNonPerformingLoanService(repoMock, cfg, apvMock, bootstrap.KafkaProducer{}).
			(*NonPerformingLoanServiceImpl)

		reqVM := &nplviewmodel.NonPerformingLoanViewModel{NplId: "del-1"}
		_, svcDto, err := svc.SetNonPerformingLoan(ctx, dto.HeaderRequest{ApprovalGUID: "appr-d"}, "D", reqVM)
		require.Error(t, err)
		require.NotNil(t, svcDto)
		repoMock.AssertExpectations(t)
		apvMock.AssertExpectations(t)
	})
}

func TestNonPerformingLoanService_SetNonPerformingLoan_Update_NeedApproval_NoProduce(t *testing.T) {
	ctx := context.Background()

	repoMock := repomocks.NewNonPerformingLoanRepository(t)
	apvMock := apvmocks.NewApprovalService(t)

	repoMock.On("GetNonPerformingLoan", ctx, mock.AnythingOfType("string")).
		Return(&model.NonPerformingLoanModel{
			NplId: "before-id",
		}, nil).Once()

	repoMock.On("ValidateNonPerformingLoan", ctx, "U", mock.AnythingOfType("*model.NonPerformingLoanModel")).
		Return(nil).Once()

	apvObj := &approvalviewmodel.ApprovalObjectRsDetailViewModel{}

	apvSvcDto := dto.ServiceDto{}
	apvSvcDto.AddMessage(dto.ServiceMessage{SvcMessageType: dto.NeedApproval, Description: "Need Approval"})

	apvMock.On("SendApproval",
		mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
		mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything,
	).Return(apvObj, apvSvcDto, nil).Once()

	var cfg *bootstrap.Container
	svc := NewNonPerformingLoanService(repoMock, cfg, apvMock, bootstrap.KafkaProducer{}).
		(*NonPerformingLoanServiceImpl)

	reqVM := &nplviewmodel.NonPerformingLoanViewModel{
		NplId: "before-id",
	}

	gotVM, svcDto, err := svc.SetNonPerformingLoan(ctx, dto.HeaderRequest{}, "U", reqVM)

	require.NoError(t, err)
	require.NotNil(t, svcDto)
	repoMock.AssertExpectations(t)
	apvMock.AssertExpectations(t)
	_ = gotVM
}

func TestNonPerformingLoanService_SetNonPerformingLoan_SetThenGetAfterError(t *testing.T) {
	ctx := context.Background()

	repoMock := repomocks.NewNonPerformingLoanRepository(t)
	apvMock := apvmocks.NewApprovalService(t)

	repoMock.On("ValidateNonPerformingLoan", ctx, "I", mock.AnythingOfType("*model.NonPerformingLoanModel")).
		Return(nil).Once()

	apvMock.On("ValidateApproval", mock.Anything, mock.MatchedBy(func(h dto.HeaderRequest) bool {
		return h.ApprovalGUID == "appr-ok"
	}), "appr-ok").Return(&dto.ServiceDto{}, nil).Once()

	repoMock.On("SetNonPerformingLoan", ctx, "I", mock.AnythingOfType("*model.NonPerformingLoanModel")).
		Return(nil).Once()

	repoMock.On("GetNonPerformingLoan", ctx, mock.AnythingOfType("string")).
		Return((*model.NonPerformingLoanModel)(nil), errors.New("after read error")).Once()

	var cfg *bootstrap.Container
	svc := NewNonPerformingLoanService(repoMock, cfg, apvMock, bootstrap.KafkaProducer{}).
		(*NonPerformingLoanServiceImpl)

	reqVM := &nplviewmodel.NonPerformingLoanViewModel{
		NplId: "", MinDpd: 1, MaxDpd: 2, Collectability: 1, Notes: "note",
	}

	_, svcDto, err := svc.SetNonPerformingLoan(ctx, dto.HeaderRequest{ApprovalGUID: "appr-ok"}, "I", reqVM)
	require.Error(t, err)
	require.NotNil(t, svcDto)
	repoMock.AssertExpectations(t)
	apvMock.AssertExpectations(t)
}

func TestNonPerformingLoanService_SetNonPerformingLoan_AfterNil_ReturnsNotFound(t *testing.T) {
	ctx := context.Background()

	repoMock := repomocks.NewNonPerformingLoanRepository(t)
	apvMock := apvmocks.NewApprovalService(t)

	repoMock.On("ValidateNonPerformingLoan", ctx, "I", mock.AnythingOfType("*model.NonPerformingLoanModel")).
		Return(nil).Once()

	apvMock.On("ValidateApproval", mock.Anything, mock.MatchedBy(func(h dto.HeaderRequest) bool {
		return h.ApprovalGUID == "appr-ok"
	}), "appr-ok").Return(&dto.ServiceDto{}, nil).Once()

	repoMock.On("SetNonPerformingLoan", ctx, "I", mock.AnythingOfType("*model.NonPerformingLoanModel")).
		Return(nil).Once()

	repoMock.On("GetNonPerformingLoan", ctx, mock.AnythingOfType("string")).
		Return((*model.NonPerformingLoanModel)(nil), nil).Once()

	var cfg *bootstrap.Container
	svc := NewNonPerformingLoanService(repoMock, cfg, apvMock, bootstrap.KafkaProducer{}).
		(*NonPerformingLoanServiceImpl)

	reqVM := &nplviewmodel.NonPerformingLoanViewModel{
		NplId: "", MinDpd: 1, MaxDpd: 10, Collectability: 1, Notes: "note",
	}

	_, svcDto, err := svc.SetNonPerformingLoan(ctx, dto.HeaderRequest{ApprovalGUID: "appr-ok"}, "I", reqVM)
	require.Error(t, err)
	require.NotNil(t, svcDto)
	repoMock.AssertExpectations(t)
	apvMock.AssertExpectations(t)
}

func TestValidateNonPerformingLoan_ApvValidateApprovalError(t *testing.T) {
	ctx := context.Background()
	repoMock := repomocks.NewNonPerformingLoanRepository(t)
	apvMock := apvmocks.NewApprovalService(t)

	repoMock.On("ValidateNonPerformingLoan", ctx, "I", mock.AnythingOfType("*model.NonPerformingLoanModel")).
		Return(nil).Once()

	apvMock.On("ValidateApproval", mock.Anything, mock.MatchedBy(func(h dto.HeaderRequest) bool {
		return h.ApprovalGUID == "appr-bad"
	}), "appr-bad").Return((*dto.ServiceDto)(nil), errors.New("apv failure")).Once()

	svc := NewNonPerformingLoanService(repoMock, nil, apvMock, bootstrap.KafkaProducer{}).
		(*NonPerformingLoanServiceImpl)

	req := &model.NonPerformingLoanModel{NplId: "n1", MinDpd: 0, MaxDpd: 1}
	_, err := svc.ValidateNonPerformingLoan(ctx, dto.HeaderRequest{ApprovalGUID: "appr-bad"}, "I", req)
	require.Error(t, err)
	repoMock.AssertExpectations(t)
	apvMock.AssertExpectations(t)
}

func TestValidateNonPerformingLoan_NplIdEmpty_ShouldAddError(t *testing.T) {
	ctx := context.Background()
	repoMock := repomocks.NewNonPerformingLoanRepository(t)
	apvMock := apvmocks.NewApprovalService(t)

	repoMock.On("ValidateNonPerformingLoan", ctx, "I", mock.AnythingOfType("*model.NonPerformingLoanModel")).
		Return(nil).Once()

	svc := NewNonPerformingLoanService(repoMock, nil, apvMock, bootstrap.KafkaProducer{}).
		(*NonPerformingLoanServiceImpl)

	req := &model.NonPerformingLoanModel{NplId: "", MinDpd: 0, MaxDpd: 1}
	msgs, err := svc.ValidateNonPerformingLoan(ctx, dto.HeaderRequest{}, "I", req)
	require.NoError(t, err)
	require.NotNil(t, msgs)

	if msgs.GetMaxSvcMessageType() < dto.Error {
		t.Fatalf("expected validation to produce error message when NplId is empty")
	}

	repoMock.AssertExpectations(t)
	apvMock.AssertExpectations(t)
}

func TestValidateNonPerformingLoan_RepoValidateError_AddsErrorMessage(t *testing.T) {
	ctx := context.Background()
	repoMock := repomocks.NewNonPerformingLoanRepository(t)
	apvMock := apvmocks.NewApprovalService(t)

	repoMock.On("ValidateNonPerformingLoan", ctx, "I", mock.AnythingOfType("*model.NonPerformingLoanModel")).
		Return(errors.New("repo validate failed")).Once()

	svc := NewNonPerformingLoanService(repoMock, nil, apvMock, bootstrap.KafkaProducer{}).
		(*NonPerformingLoanServiceImpl)

	req := &model.NonPerformingLoanModel{NplId: "x", MinDpd: 0, MaxDpd: 1}
	msgs, err := svc.ValidateNonPerformingLoan(ctx, dto.HeaderRequest{ApprovalGUID: ""}, "I", req)

	require.Error(t, err)
	require.NotNil(t, msgs)
	if msgs.GetMaxSvcMessageType() < dto.Error {
		t.Fatalf("expected validation to produce error message when repo.ValidateNonPerformingLoan fails")
	}

	repoMock.AssertExpectations(t)
	apvMock.AssertExpectations(t)
}

func TestValidateNonPerformingLoan_MinOrMaxNegative(t *testing.T) {
	ctx := context.Background()
	repoMock := repomocks.NewNonPerformingLoanRepository(t)
	apvMock := apvmocks.NewApprovalService(t)

	repoMock.On("ValidateNonPerformingLoan", ctx, "I", mock.AnythingOfType("*model.NonPerformingLoanModel")).
		Return(nil).Once()

	svc := NewNonPerformingLoanService(repoMock, nil, apvMock, bootstrap.KafkaProducer{}).
		(*NonPerformingLoanServiceImpl)

	req := &model.NonPerformingLoanModel{NplId: "n1", MinDpd: -5, MaxDpd: 10}
	msgs, err := svc.ValidateNonPerformingLoan(ctx, dto.HeaderRequest{}, "I", req)
	require.NoError(t, err)
	require.NotNil(t, msgs)
	if msgs.GetMaxSvcMessageType() < dto.Error {
		t.Fatalf("expected error when MinDpd is negative")
	}
	repoMock.AssertExpectations(t)
	apvMock.AssertExpectations(t)
}

func TestSetNonPerformingLoan_GetBeforeErrorReturns(t *testing.T) {
	ctx := context.Background()
	repoMock := repomocks.NewNonPerformingLoanRepository(t)
	apvMock := apvmocks.NewApprovalService(t)

	repoMock.On("GetNonPerformingLoan", ctx, mock.AnythingOfType("string")).Return((*model.
		NonPerformingLoanModel)(nil), errors.New("get before error")).Once()

	svc := NewNonPerformingLoanService(repoMock, nil, apvMock, bootstrap.KafkaProducer{}).
		(*NonPerformingLoanServiceImpl)

	reqVM := &nplviewmodel.NonPerformingLoanViewModel{NplId: "id-before"}
	_, svcDto, err := svc.SetNonPerformingLoan(ctx, dto.HeaderRequest{}, "U", reqVM)
	require.Error(t, err)
	require.NotNil(t, svcDto)
	repoMock.AssertExpectations(t)
	apvMock.AssertExpectations(t)
}

func TestSetNonPerformingLoan_Delete_BeforeNil_NotFound(t *testing.T) {
	ctx := context.Background()
	repoMock := repomocks.NewNonPerformingLoanRepository(t)
	apvMock := apvmocks.NewApprovalService(t)

	repoMock.On("GetNonPerformingLoan", ctx, mock.AnythingOfType("string")).
		Return((*model.NonPerformingLoanModel)(nil), nil).Once()

	svc := NewNonPerformingLoanService(repoMock, nil, apvMock, bootstrap.KafkaProducer{}).
		(*NonPerformingLoanServiceImpl)

	reqVM := &nplviewmodel.NonPerformingLoanViewModel{NplId: "missing-del"}
	_, svcDto, err := svc.SetNonPerformingLoan(ctx, dto.HeaderRequest{}, "D", reqVM)
	require.Error(t, err)
	require.NotNil(t, svcDto)
	repoMock.AssertExpectations(t)
	apvMock.AssertExpectations(t)
}

func TestValidateNonPerformingLoan_ApprovalGuidPresent_ApvReturnsMessages(t *testing.T) {
	ctx := context.Background()
	repoMock := repomocks.NewNonPerformingLoanRepository(t)
	apvMock := apvmocks.NewApprovalService(t)

	repoMock.On("ValidateNonPerformingLoan", ctx, "I", mock.AnythingOfType("*model.NonPerformingLoanModel")).
		Return(nil).Once()

	apvRet := &dto.ServiceDto{}
	apvRet.AddMessage(dto.ServiceMessage{SvcMessageType: dto.Warning, Description: "approval warning"})
	apvMock.On("ValidateApproval", mock.Anything, mock.MatchedBy(func(h dto.HeaderRequest) bool {
		return h.ApprovalGUID == "appr-warn"
	}), "appr-warn").Return(apvRet, nil).Once()

	svc := NewNonPerformingLoanService(repoMock, nil, apvMock, bootstrap.KafkaProducer{}).
		(*NonPerformingLoanServiceImpl)

	req := &model.NonPerformingLoanModel{NplId: "n2", MinDpd: 1, MaxDpd: 2}
	msgs, err := svc.ValidateNonPerformingLoan(ctx, dto.HeaderRequest{ApprovalGUID: "appr-warn"}, "I", req)
	require.NoError(t, err)
	require.NotNil(t, msgs)
	if msgs.GetMaxSvcMessageType() < dto.Warning {
		t.Fatalf("expected at least warning messages from approval validation")
	}
	repoMock.AssertExpectations(t)
	apvMock.AssertExpectations(t)
}

func TestSetNonPerformingLoan_SetThenGetAfterNil_TriggersNotFound(t *testing.T) {
	ctx := context.Background()
	repoMock := repomocks.NewNonPerformingLoanRepository(t)
	apvMock := apvmocks.NewApprovalService(t)

	repoMock.On("ValidateNonPerformingLoan", ctx, "I", mock.AnythingOfType("*model.NonPerformingLoanModel")).
		Return(nil).Once()
	apvMock.On("ValidateApproval", mock.Anything, mock.Anything, mock.Anything).Return(&dto.ServiceDto{}, nil).
		Once()
	repoMock.On("SetNonPerformingLoan", ctx, "I", mock.AnythingOfType("*model.NonPerformingLoanModel")).Return(nil).Once()
	repoMock.On("GetNonPerformingLoan", ctx, mock.AnythingOfType("string")).Return((*model.
		NonPerformingLoanModel)(nil), nil).Once()

	svc := NewNonPerformingLoanService(repoMock, nil, apvMock, bootstrap.KafkaProducer{}).
		(*NonPerformingLoanServiceImpl)

	reqVM := &nplviewmodel.NonPerformingLoanViewModel{NplId: "", MinDpd: 1, MaxDpd: 2, Notes: "n"}
	_, svcDto, err := svc.SetNonPerformingLoan(ctx, dto.HeaderRequest{ApprovalGUID: "appr-1"}, "I", reqVM)
	require.Error(t, err)
	require.NotNil(t, svcDto)
	repoMock.AssertExpectations(t)
	apvMock.AssertExpectations(t)
}

func TestSetNonPerformingLoan_ReturnsValidationExceptionWhenValidateProducesError(t *testing.T) {
	ctx := context.Background()

	repo := repomocks.NewNonPerformingLoanRepository(t)
	apv := apvmocks.NewApprovalService(t)

	repo.On("ValidateNonPerformingLoan", ctx, "I", mock.AnythingOfType("*model.NonPerformingLoanModel")).Return(nil).Once()

	svc := NewNonPerformingLoanService(repo, nil, apv, bootstrap.KafkaProducer{}).(*NonPerformingLoanServiceImpl)

	reqVM := &nplviewmodel.NonPerformingLoanViewModel{
		NplId:  "",
		MinDpd: 10,
		MaxDpd: 5,
		Notes:  "note",
	}

	_, svcDto, err := svc.SetNonPerformingLoan(ctx, dto.HeaderRequest{ApprovalGUID: ""}, "I", reqVM)

	require.Error(t, err)
	require.NotNil(t, svcDto)

	repo.AssertExpectations(t)
	apv.AssertExpectations(t)
}
