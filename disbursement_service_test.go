package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"gitlab.ocbcnisp.com/ocbc/h-lending/squad-digital-lending/ultrons/losbase.git/baselib/dto"
	"gitlab.ocbcnisp.com/ocbc/h-lending/squad-digital-lending/ultrons/losbase.git/bootstrap"
	"gitlab.ocbcnisp.com/ocbc/h-lending/squad-digital-lending/ultrons/losbase.git/src/disbursement/mocks"
	"gitlab.ocbcnisp.com/ocbc/h-lending/squad-digital-lending/ultrons/losbase.git/src/disbursement/model"
	"gitlab.ocbcnisp.com/ocbc/h-lending/squad-digital-lending/ultrons/losbase.git/src/disbursement/viewmodel"
)

func sampleDisbursementModel() *model.DisbursementModel {
	return &model.DisbursementModel{
		GUID:      "guid-1",
		BatchID:   "BATCH-1",
		TellerID:  "0001",
		TransDate: "20220101",
	}
}

// ---------------------------------------------------------------------------
// ProcessDisbursement
// ---------------------------------------------------------------------------

func TestDisbursementService_ProcessDisbursement(t *testing.T) {
	ctx := context.Background()
	cfg := &bootstrap.Container{}

	tests := []struct {
		name      string
		setupMock func(repo *mocks.DisbursementRepository)
		vm        viewmodel.DisbursementViewModel
		wantMsgs  int
	}{
		{
			name: "success - pending found and set ok",
			setupMock: func(repo *mocks.DisbursementRepository) {
				m := sampleDisbursementModel()
				repo.On("GetPendingDisbursement", ctx, "guid-1").Return(m, nil).Once()
				repo.On("SetDisbursement", ctx, mock.AnythingOfType("*model.DisbursementModel")).Return(nil).Once()
			},
			vm:       viewmodel.DisbursementViewModel{GUID: "guid-1"},
			wantMsgs: 0,
		},
		{
			name: "guid not found -> service returns message 'guid not found'",
			setupMock: func(repo *mocks.DisbursementRepository) {
				repo.On("GetPendingDisbursement", ctx, "missing-guid").Return(nil, errors.New("not found")).Once()
			},
			vm:       viewmodel.DisbursementViewModel{GUID: "missing-guid"},
			wantMsgs: 1,
		},
		{
			name: "set disbursement returns error -> 1 message",
			setupMock: func(repo *mocks.DisbursementRepository) {
				m := sampleDisbursementModel()
				repo.On("GetPendingDisbursement", ctx, "guid-1").Return(m, nil).Once()
				repo.On("SetDisbursement", ctx, mock.AnythingOfType("*model.DisbursementModel")).
					Return(errors.New("already started")).Once()
			},
			vm:       viewmodel.DisbursementViewModel{GUID: "guid-1"},
			wantMsgs: 1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repoMock := mocks.NewDisbursementRepository(t)
			if tc.setupMock != nil {
				tc.setupMock(repoMock)
			}

			svc := &DisbursementServiceImpl{repository: repoMock, cfg: cfg}

			res, err := svc.ProcessDisbursement(ctx, tc.vm)
			require.NoError(t, err)
			require.NotNil(t, res)
			assert.Equal(t, tc.wantMsgs, len(res.Messages))

			repoMock.AssertExpectations(t)
		})
	}
}

// ---------------------------------------------------------------------------
// RetryDisbursement
// ---------------------------------------------------------------------------

func TestDisbursementService_RetryDisbursement(t *testing.T) {
	ctx := context.Background()
	cfg := &bootstrap.Container{}

	tests := []struct {
		name      string
		setupMock func(repo *mocks.DisbursementRepository)
		vm        viewmodel.DisbursementViewModel
		wantMsgs  int
	}{
		{
			name: "success retry - disbursement found and set ok",
			setupMock: func(repo *mocks.DisbursementRepository) {
				m := sampleDisbursementModel()
				repo.On("GetDisbursement", ctx, "guid-1").Return(m, nil).Once()
				repo.On("SetDisbursement", ctx, mock.MatchedBy(func(x any) bool {
					mm, ok := x.(*model.DisbursementModel)
					if !ok {
						return false
					}
					if mm.RetryGuid != "guid-1" {
						return false
					}
					if mm.BatchID != "" {
						return false
					}
					if mm.GUID == "guid-1" {
						return false
					}
					if len(mm.TransDate) != 8 {
						return false
					}
					return true
				})).Return(nil).Once()
			},
			vm:       viewmodel.DisbursementViewModel{GUID: "guid-1"},
			wantMsgs: 0,
		},
		{
			name: "guid not found -> returns message",
			setupMock: func(repo *mocks.DisbursementRepository) {
				repo.On("GetDisbursement", ctx, "missing-guid").Return(nil, errors.New("not found")).Once()
			},
			vm:       viewmodel.DisbursementViewModel{GUID: "missing-guid"},
			wantMsgs: 1,
		},
		{
			name: "set disbursement error -> returns message",
			setupMock: func(repo *mocks.DisbursementRepository) {
				m := sampleDisbursementModel()
				repo.On("GetDisbursement", ctx, "guid-1").Return(m, nil).Once()
				repo.On("SetDisbursement", ctx, mock.AnythingOfType("*model.DisbursementModel")).
					Return(errors.New("db error")).Once()
			},
			vm:       viewmodel.DisbursementViewModel{GUID: "guid-1"},
			wantMsgs: 1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repoMock := mocks.NewDisbursementRepository(t)
			if tc.setupMock != nil {
				tc.setupMock(repoMock)
			}

			svc := &DisbursementServiceImpl{repository: repoMock, cfg: cfg}

			res, err := svc.RetryDisbursement(ctx, tc.vm)
			require.NoError(t, err)
			require.NotNil(t, res)
			assert.Equal(t, tc.wantMsgs, len(res.Messages))

			repoMock.AssertExpectations(t)
		})
	}
}

// ---------------------------------------------------------------------------
// GetDisbursements
// ---------------------------------------------------------------------------

func TestDisbursementService_GetDisbursements(t *testing.T) {
	ctx := context.Background()
	cfg := &bootstrap.Container{}

	tests := []struct {
		name          string
		setupMock     func(repo *mocks.DisbursementRepository)
		wantLen       int
		wantPage      *dto.PageInfo
		wantErr       bool
		wantGUID      string // asserted on first item (success only)
		wantDebetAcct int64  // asserted on first item (success only)
		wantDebetAmt  int64  // asserted on first item (success only)
	}{
		{
			name: "success - mapping",
			setupMock: func(repo *mocks.DisbursementRepository) {
				models := []model.DisbursementModel{
					{
						GUID:      "g1",
						BatchID:   "B1",
						TellerID:  "0001",
						DebetAcct: "00000012345",
						DebetAmt:  "00000001000",
						TransDate: "20220101",
					},
				}
				page := &dto.PageInfo{CurrentPageIndex: 1, RowsPerPage: 10, TotalAvailableItems: 1}
				repo.On("GetDisbursements", ctx, "id", "from", "to", "0001", "0002", "N", mock.Anything).
					Return(&models, page, nil).Once()
			},
			wantLen:       1,
			wantPage:      &dto.PageInfo{CurrentPageIndex: 1, RowsPerPage: 10, TotalAvailableItems: 1},
			wantGUID:      "g1",
			wantDebetAcct: 12345,
			wantDebetAmt:  1000,
		},
		{
			name: "error - repo returns error",
			setupMock: func(repo *mocks.DisbursementRepository) {
				repo.On("GetDisbursements", ctx, "id", "from", "to", "0001", "0002", "N", mock.Anything).
					Return(nil, nil, errors.New("db error")).Once()
			},
			wantLen:  0,
			wantPage: nil,
			wantErr:  true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repoMock := mocks.NewDisbursementRepository(t)
			tc.setupMock(repoMock)

			svc := &DisbursementServiceImpl{repository: repoMock, cfg: cfg}

			pagination := dto.Pagination{}
			vms, p, err := svc.GetDisbursements(ctx, "id", "from", "to", "0001", "0002", "N", pagination)

			if tc.wantErr {
				require.Error(t, err)
				assert.Nil(t, vms)
				assert.Nil(t, p)
				repoMock.AssertExpectations(t)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, vms)
			require.Equal(t, tc.wantLen, len(*vms))
			assert.Equal(t, tc.wantGUID, (*vms)[0].GUID)
			assert.Equal(t, tc.wantDebetAcct, (*vms)[0].DebetAcct)
			assert.Equal(t, tc.wantDebetAmt, (*vms)[0].DebetAmt)
			assert.Equal(t, tc.wantPage, p)
			repoMock.AssertExpectations(t)
		})
	}
}

// ---------------------------------------------------------------------------
// GetDisbursement
// ---------------------------------------------------------------------------

func TestDisbursementService_GetDisbursement(t *testing.T) {
	ctx := context.Background()
	cfg := &bootstrap.Container{}

	tests := []struct {
		name        string
		guid        string
		setupMock   func(repo *mocks.DisbursementRepository)
		wantErr     bool
		wantGUID    string
		wantBatchID string
	}{
		{
			name: "success",
			guid: "g-123",
			setupMock: func(repo *mocks.DisbursementRepository) {
				m := &model.DisbursementModel{
					GUID:      "g-123",
					BatchID:   "B-1",
					TellerID:  "0001",
					DebetAcct: "0000012345",
					DebetAmt:  "00000001000",
					TransDate: "20220101",
				}
				repo.On("GetDisbursement", ctx, "g-123").Return(m, nil).Once()
			},
			wantGUID:    "g-123",
			wantBatchID: "B-1",
		},
		{
			name: "error - repo returns error",
			guid: "g-err",
			setupMock: func(repo *mocks.DisbursementRepository) {
				repo.On("GetDisbursement", ctx, "g-err").
					Return((*model.DisbursementModel)(nil), errors.New("db error")).Once()
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repoMock := mocks.NewDisbursementRepository(t)
			tc.setupMock(repoMock)

			svc := &DisbursementServiceImpl{repository: repoMock, cfg: cfg}

			got, err := svc.GetDisbursement(ctx, tc.guid)

			if tc.wantErr {
				require.Error(t, err)
				assert.Nil(t, got)
				repoMock.AssertExpectations(t)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, got)

			// Check the fields that are safe to assert without relying on cfg.CopyStruct doing conversions.
			assert.Equal(t, tc.wantGUID, got.GUID)
			assert.Equal(t, tc.wantBatchID, got.BatchID)

			repoMock.AssertExpectations(t)
		})
	}
}

// ---------------------------------------------------------------------------
// GetPendingDisbursements (list mapping) - success and error
// ---------------------------------------------------------------------------

func TestDisbursementService_GetPendingDisbursements(t *testing.T) {
	ctx := context.Background()
	cfg := &bootstrap.Container{}

	tests := []struct {
		name      string
		setupMock func(repo *mocks.DisbursementRepository)
		wantLen   int
		wantPage  *dto.PageInfo
		wantErr   bool
	}{
		{
			name: "success - mapping list",
			setupMock: func(repo *mocks.DisbursementRepository) {
				models := []model.DisbursementModel{
					{
						GUID:      "g1",
						BatchID:   "B1",
						TellerID:  "0001",
						DebetAcct: "00000001000",
						DebetAmt:  "00000000100",
						TransDate: "20220101",
					},
				}
				page := &dto.PageInfo{CurrentPageIndex: 1, RowsPerPage: 10, TotalAvailableItems: 1}
				repo.On("GetPendingDisbursements", ctx, "id", "from", "to", "0001", "0002", mock.Anything).
					Return(&models, page, nil).Once()
			},
			wantLen:  1,
			wantPage: &dto.PageInfo{CurrentPageIndex: 1, RowsPerPage: 10, TotalAvailableItems: 1},
			wantErr:  false,
		},
		{
			name: "error - repo returns error",
			setupMock: func(repo *mocks.DisbursementRepository) {
				repo.On("GetPendingDisbursements", ctx, "id", "from", "to", "0001", "0002", mock.Anything).
					Return(nil, nil, errors.New("db error")).Once()
			},
			wantLen:  0,
			wantPage: nil,
			wantErr:  true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repoMock := mocks.NewDisbursementRepository(t)
			tc.setupMock(repoMock)

			svc := &DisbursementServiceImpl{repository: repoMock, cfg: cfg}

			pagination := dto.Pagination{}
			vms, page, err := svc.GetPendingDisbursements(ctx, "id", "from", "to", "0001", "0002", pagination)

			if tc.wantErr {
				require.Error(t, err)
				assert.Nil(t, vms)
				assert.Nil(t, page)
				repoMock.AssertExpectations(t)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, vms)
			assert.Equal(t, tc.wantLen, len(*vms))
			assert.Equal(t, tc.wantPage, page)
			repoMock.AssertExpectations(t)
		})
	}
}

// ---------------------------------------------------------------------------
// GetDisbursementList and GetPendingDisbursementList (list mapping + error)
// ---------------------------------------------------------------------------

func TestDisbursementService_GetDisbursementListMethods(t *testing.T) {
	ctx := context.Background()
	cfg := &bootstrap.Container{}

	const (
		methodList        = "list"
		methodPendingList = "pendinglist"
	)

	tests := []struct {
		name      string
		method    string // methodList or methodPendingList
		setupMock func(repo *mocks.DisbursementRepository)
		wantLen   int
		wantPage  *dto.PageInfo
		wantErr   bool
	}{
		{
			name:   "GetDisbursementList success mapping",
			method: methodList,
			setupMock: func(repo *mocks.DisbursementRepository) {
				models := []model.DisbursementModel{
					{
						GUID:      "glist1",
						BatchID:   "BL1",
						TellerID:  "0002",
						TransDate: "20220102",
					},
				}
				page := &dto.PageInfo{CurrentPageIndex: 1, RowsPerPage: 10, TotalAvailableItems: 1}
				repo.On("GetDisbursementList", ctx, "App", "Prod", "Prog", mock.Anything, mock.Anything,
					"STAT", mock.Anything).
					Return(&models, page, nil).Once()
			},
			wantLen:  1,
			wantPage: &dto.PageInfo{CurrentPageIndex: 1, RowsPerPage: 10, TotalAvailableItems: 1},
			wantErr:  false,
		},
		{
			name:   "GetDisbursementList repo error",
			method: methodList,
			setupMock: func(repo *mocks.DisbursementRepository) {
				repo.On("GetDisbursementList", ctx, "App", "Prod", "Prog", mock.Anything, mock.Anything,
					"STAT", mock.Anything).
					Return(nil, nil, errors.New("db error")).Once()
			},
			wantLen:  0,
			wantPage: nil,
			wantErr:  true,
		},
		{
			name:   "GetPendingDisbursementList success mapping",
			method: methodPendingList,
			setupMock: func(repo *mocks.DisbursementRepository) {
				models := []model.DisbursementModel{
					{
						GUID:      "gpl1",
						BatchID:   "BP1",
						TellerID:  "0003",
						TransDate: "20220103",
					},
				}
				page := &dto.PageInfo{CurrentPageIndex: 2, RowsPerPage: 5, TotalAvailableItems: 7}
				repo.On("GetPendingDisbursementList", ctx, "App", "Prod", "Prog", mock.Anything, mock.
					Anything, mock.Anything).
					Return(&models, page, nil).Once()
			},
			wantLen:  1,
			wantPage: &dto.PageInfo{CurrentPageIndex: 2, RowsPerPage: 5, TotalAvailableItems: 7},
			wantErr:  false,
		},
		{
			name:   "GetPendingDisbursementList repo error",
			method: methodPendingList,
			setupMock: func(repo *mocks.DisbursementRepository) {
				repo.On("GetPendingDisbursementList", ctx, "App", "Prod", "Prog", mock.Anything, mock.
					Anything, mock.Anything).
					Return(nil, nil, errors.New("db error")).Once()
			},
			wantLen:  0,
			wantPage: nil,
			wantErr:  true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repoMock := mocks.NewDisbursementRepository(t)
			tc.setupMock(repoMock)

			svc := &DisbursementServiceImpl{repository: repoMock, cfg: cfg}

			// Use nil pointers for DateFrom/DateTo to keep it simple
			var dateFrom *time.Time
			var dateTo *time.Time
			pagination := dto.Pagination{}

			// Call the method under test, then normalise the result so that
			// the assertions below are written only once.
			var (
				gotNil  bool
				gotLen  int
				gotPage *dto.PageInfo
				gotErr  error
			)

			switch tc.method {
			case methodList:
				vms, page, err := svc.GetDisbursementList(ctx, "App", "Prod", "Prog", dateFrom, dateTo, "STAT", pagination)
				gotNil, gotPage, gotErr = vms == nil, page, err
				if vms != nil {
					gotLen = len(*vms)
				}
			case methodPendingList:
				vms, page, err := svc.GetPendingDisbursementList(ctx, "App", "Prod", "Prog", dateFrom, dateTo, pagination)
				gotNil, gotPage, gotErr = vms == nil, page, err
				if vms != nil {
					gotLen = len(*vms)
				}
			default:
				t.Fatalf("unknown method %q", tc.method)
			}

			if tc.wantErr {
				require.Error(t, gotErr)
				assert.True(t, gotNil, "expected nil result on error")
				assert.Nil(t, gotPage)
			} else {
				require.NoError(t, gotErr)
				require.False(t, gotNil, "expected non-nil result")
				assert.Equal(t, tc.wantLen, gotLen)
				assert.Equal(t, tc.wantPage, gotPage)
			}

			repoMock.AssertExpectations(t)
		})
	}
}
