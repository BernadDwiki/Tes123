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
	loscustomerModel "gitlab.ocbcnisp.com/ocbc/h-lending/squad-digital-lending/ultrons/losbase.git/src/loscustomer/model"
	"gitlab.ocbcnisp.com/ocbc/h-lending/squad-digital-lending/ultrons/losbase.git/src/report/mocks"
	"gitlab.ocbcnisp.com/ocbc/h-lending/squad-digital-lending/ultrons/losbase.git/src/report/model"
	"gitlab.ocbcnisp.com/ocbc/h-lending/squad-digital-lending/ultrons/losbase.git/src/report/viewmodel"
	sicsmodel "gitlab.ocbcnisp.com/ocbc/h-lending/squad-digital-lending/ultrons/losbase.git/src/sics/model"
)

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

func ptrTo[T any](v T) *T { return &v }

// lenOf normalises a *[]T result so the assertions can be written only once.
func lenOf[T any](p *[]T) (isNil bool, n int) {
	if p == nil {
		return true, 0
	}
	return false, len(*p)
}

// ---------------------------------------------------------------------------
// Get...Cursor methods that only copy the request, call the repository and
// copy the response (success + repository error)
// ---------------------------------------------------------------------------

func TestReportService_CursorMethods(t *testing.T) {
	ctx := context.Background()
	cfg := &bootstrap.Container{}

	const rowsPerPage = 10
	wantCI := &dto.CursorInfo{}

	tests := []struct {
		name       string
		method     string
		repoMethod string
		repoRet    any   // value returned by the repository on success
		extraArgs  []any // extra repository args after rowsPerPage
		wantErr    bool
	}{
		{name: "FlowReport success", method: "Flow", repoMethod: "GetFlowReportCursor",
			repoRet: &[]model.FlowReportModel{{}}},
		{name: "FlowReport repo error", method: "Flow", repoMethod: "GetFlowReportCursor", wantErr: true},

		{name: "ApplicationReport success", method: "Application", repoMethod: "GetApplicationReportCursor",
			repoRet: &[]model.ApplicationReportModel{{}}},
		{name: "ApplicationReport repo error", method: "Application", repoMethod: "GetApplicationReportCursor", wantErr: true},

		{name: "TATReport success - isDownloadCC forwarded", method: "TAT", repoMethod: "GetTATReportCursor",
			repoRet: &[]model.TATReportModel{{}}, extraArgs: []any{true}},
		{name: "TATReport repo error", method: "TAT", repoMethod: "GetTATReportCursor",
			extraArgs: []any{true}, wantErr: true},

		{name: "ChannelingReport success", method: "Channeling", repoMethod: "GetChannelingReportCursor",
			repoRet: &[]model.ChannelingReportModel{{}}},
		{name: "ChannelingReport repo error", method: "Channeling", repoMethod: "GetChannelingReportCursor", wantErr: true},

		{name: "BatchChannelingProcess success", method: "BatchChanneling", repoMethod: "GetBatchChannelingReportCoursor",
			repoRet: &[]model.BatchChannelingReportModel{{}}},
		{name: "BatchChannelingProcess repo error", method: "BatchChanneling", repoMethod: "GetBatchChannelingReportCoursor", wantErr: true},

		{name: "CbasRequestLogs success", method: "CbasLogs", repoMethod: "GetCbasRequestLogsReportCursor",
			repoRet: &[]model.CbasLogReportModel{{}}},
		{name: "CbasRequestLogs repo error", method: "CbasLogs", repoMethod: "GetCbasRequestLogsReportCursor", wantErr: true},

		{name: "SICSLogs success", method: "SICSLogs", repoMethod: "GetSICSLogsReportCursor",
			repoRet: &[]sicsmodel.SICSModel{{}}},
		{name: "SICSLogs repo error", method: "SICSLogs", repoMethod: "GetSICSLogsReportCursor", wantErr: true},

		{name: "WorkflowActivity success", method: "WorkflowActivity", repoMethod: "GetWorkflowActivityReportCursor",
			repoRet: &[]model.WorkflowActivityReportModel{{}}},
		{name: "WorkflowActivity repo error", method: "WorkflowActivity", repoMethod: "GetWorkflowActivityReportCursor", wantErr: true},

		{name: "FlowQueue success", method: "FlowQueue", repoMethod: "GetFlowQueueReport",
			repoRet: &[]loscustomerModel.LosOriginationQueue{{}}},
		{name: "FlowQueue repo error", method: "FlowQueue", repoMethod: "GetFlowQueueReport", wantErr: true},

		{name: "BrokerFee success", method: "BrokerFee", repoMethod: "GetBrokerFeeReport",
			repoRet: &[]model.BrokerFeeReportModel{{}}},
		{name: "BrokerFee repo error", method: "BrokerFee", repoMethod: "GetBrokerFeeReport", wantErr: true},

		{name: "FlowInterface success", method: "FlowInterface", repoMethod: "GetFlowInterface",
			repoRet: &[]model.FlowInterfaceReportModel{{}}},
		{name: "FlowInterface repo error", method: "FlowInterface", repoMethod: "GetFlowInterface", wantErr: true},

		{name: "FlowPerformance success", method: "FlowPerformance", repoMethod: "GetFlowPerformanceReport",
			repoRet: &[]model.FlowPerformanceModel{{}}},
		{name: "FlowPerformance repo error", method: "FlowPerformance", repoMethod: "GetFlowPerformanceReport", wantErr: true},

		{name: "DeviationReport success", method: "Deviation", repoMethod: "GetDeviationReportCursor",
			repoRet: &[]model.DeviationReportModel{{}}},
		{name: "DeviationReport repo error", method: "Deviation", repoMethod: "GetDeviationReportCursor", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repoMock := mocks.NewReportRepository(t)

			repoCtx := any(ctx)
			if tc.method == "Channeling" {
				// The service may wrap/replace the incoming context before calling the repository.
				repoCtx = mock.Anything
			}
			args := append([]any{repoCtx, mock.Anything, rowsPerPage}, tc.extraArgs...)
			call := repoMock.On(tc.repoMethod, args...)
			if tc.wantErr {
				call.Return(nil, nil, errors.New("db error")).Once()
			} else {
				call.Return(tc.repoRet, wantCI, nil).Once()
			}

			svc := &ReportServiceImpl{repository: repoMock, cfg: cfg}

			var (
				gotNil bool
				gotLen int
				gotCI  *dto.CursorInfo
				gotErr error
			)

			switch tc.method {
			case "Flow":
				vms, ci, err := svc.GetFlowReportCursor(ctx, &viewmodel.FlowReportQueryViewModel{RowsPerPage: rowsPerPage})
				gotNil, gotLen = lenOf(vms)
				gotCI, gotErr = ci, err
			case "Application":
				vms, ci, err := svc.GetApplicationReportCursor(ctx, &viewmodel.ApplicationReportQueryViewModel{RowsPerPage: rowsPerPage})
				gotNil, gotLen = lenOf(vms)
				gotCI, gotErr = ci, err
			case "TAT":
				vms, ci, err := svc.GetTATReportCursor(ctx, &viewmodel.TATReportQueryViewModel{RowsPerPage: rowsPerPage, IsDownloadCC: true})
				gotNil, gotLen = lenOf(vms)
				gotCI, gotErr = ci, err
			case "Channeling":
				vms, ci, err := svc.GetChannelingReportCursor(ctx, &viewmodel.ChannelingReportQueryViewModel{RowsPerPage: rowsPerPage})
				gotNil, gotLen = lenOf(vms)
				gotCI, gotErr = ci, err
			case "BatchChanneling":
				vms, ci, err := svc.GetBatchChannelingProcessCursor(ctx, &viewmodel.BatchChannelingReportQueryViewModel{RowsPerPage: rowsPerPage})
				gotNil, gotLen = lenOf(vms)
				gotCI, gotErr = ci, err
			case "CbasLogs":
				vms, ci, err := svc.GetCbasRequestLogsReportCursor(ctx, &viewmodel.CbasLogReportQueryViewModel{RowsPerPage: rowsPerPage})
				gotNil, gotLen = lenOf(vms)
				gotCI, gotErr = ci, err
			case "SICSLogs":
				vms, ci, err := svc.GetSICSLogsReportCursor(ctx, &viewmodel.SICSLogReportQueryViewModel{RowsPerPage: rowsPerPage})
				gotNil, gotLen = lenOf(vms)
				gotCI, gotErr = ci, err
			case "WorkflowActivity":
				vms, ci, err := svc.GetWorkflowActivityReportCursor(ctx, &viewmodel.WorkflowActivityReportQueryViewModel{RowsPerPage: rowsPerPage})
				gotNil, gotLen = lenOf(vms)
				gotCI, gotErr = ci, err
			case "FlowQueue":
				vms, ci, err := svc.GetFlowQueueReportCursor(ctx, &viewmodel.FlowQueueReportQueryViewModel{RowsPerPage: rowsPerPage})
				gotNil, gotLen = lenOf(vms)
				gotCI, gotErr = ci, err
			case "BrokerFee":
				vms, ci, err := svc.GetBrokerFeeReportCursor(ctx, &viewmodel.BrokerFeeReportQueryViewModel{RowsPerPage: rowsPerPage})
				gotNil, gotLen = lenOf(vms)
				gotCI, gotErr = ci, err
			case "FlowInterface":
				vms, ci, err := svc.GetFlowInterface(ctx, &viewmodel.FlowInterfaceReportQueryViewModel{RowsPerPage: rowsPerPage})
				gotNil, gotLen = lenOf(vms)
				gotCI, gotErr = ci, err
			case "FlowPerformance":
				vms, ci, err := svc.GetFlowPerformanceReport(ctx, &model.FlowPerformanceQueryModel{RowsPerPage: rowsPerPage})
				gotNil, gotLen = lenOf(vms)
				gotCI, gotErr = ci, err
			case "Deviation":
				vms, ci, err := svc.GetDeviationReportCursor(ctx, &viewmodel.DeviationReportQueryViewModel{RowsPerPage: rowsPerPage})
				gotNil, gotLen = lenOf(vms)
				gotCI, gotErr = ci, err
			default:
				t.Fatalf("unknown method %q", tc.method)
			}

			if tc.wantErr {
				require.Error(t, gotErr)
				assert.True(t, gotNil, "expected nil result on error")
				assert.Nil(t, gotCI)
			} else {
				require.NoError(t, gotErr)
				require.False(t, gotNil, "expected non-nil result")
				assert.Equal(t, 1, gotLen)
				assert.Equal(t, wantCI, gotCI)
			}

			repoMock.AssertExpectations(t)
		})
	}
}

// ---------------------------------------------------------------------------
// GetBatchChannelingDetailProcessCursor
// ---------------------------------------------------------------------------

func TestReportService_GetBatchChannelingDetailProcessCursor(t *testing.T) {
	ctx := context.Background()
	cfg := &bootstrap.Container{}

	const rowsPerPage = 10

	// repoReturningBody expects the repository to be called with wantFileName
	// and returns a detail model that has one body row ("a", "b").
	repoReturningBody := func(wantFileName string, body []model.BatchChannelingDetailReportBodyModel) func(repo *mocks.ReportRepository) {
		return func(repo *mocks.ReportRepository) {
			repo.On("GetBatchChannelingDetailReportCoursor", ctx,
				mock.MatchedBy(func(q *model.BatchChannelingDetailReportQueryModel) bool {
					return q.FilterByFileName == wantFileName
				}), rowsPerPage).
				Return(&model.BatchChannelingDetailReportModel{Body: body}, &dto.CursorInfo{}, nil).Once()
		}
	}

	tests := []struct {
		name         string
		fileName     string
		setupMock    func(repo *mocks.ReportRepository)
		wantErr      bool
		wantBodyLen  int
		wantBodyData string // asserted on first body row
	}{
		{
			name:     "validation error - filterByFileName empty",
			fileName: "",
			wantErr:  true,
		},
		{
			name:     "success - file name without /result_ keeps body untouched",
			fileName: "batch/file.txt",
			setupMock: repoReturningBody("batch/file.txt",
				[]model.BatchChannelingDetailReportBodyModel{{BodyData: "a", Response: "b"}}),
			wantBodyLen:  1,
			wantBodyData: "a",
		},
		{
			name:     "success - /result_ is replaced and body data joined with response",
			fileName: "batch/result_file.txt",
			setupMock: repoReturningBody("batch/file.txt",
				[]model.BatchChannelingDetailReportBodyModel{{BodyData: "a", Response: "b"}}),
			wantBodyLen:  1,
			wantBodyData: "a|b",
		},
		{
			name:         "success - /result_ with nil body",
			fileName:     "batch/result_file.txt",
			setupMock:    repoReturningBody("batch/file.txt", nil),
			wantBodyLen:  0,
			wantBodyData: "",
		},
		{
			name:     "error - repo returns error",
			fileName: "batch/file.txt",
			setupMock: func(repo *mocks.ReportRepository) {
				repo.On("GetBatchChannelingDetailReportCoursor", ctx, mock.Anything, rowsPerPage).
					Return(nil, nil, errors.New("db error")).Once()
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repoMock := mocks.NewReportRepository(t)
			if tc.setupMock != nil {
				tc.setupMock(repoMock)
			}

			svc := &ReportServiceImpl{repository: repoMock, cfg: cfg}

			got, ci, err := svc.GetBatchChannelingDetailProcessCursor(ctx, &viewmodel.BatchChannelingDetailReportQueryViewModel{
				FilterByFileName: tc.fileName,
				RowsPerPage:      rowsPerPage,
			})

			if tc.wantErr {
				require.Error(t, err)
				assert.Nil(t, got)
				assert.Nil(t, ci)
				repoMock.AssertExpectations(t)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, got)
			assert.NotNil(t, ci)

			// NOTE: adjust the field names below if the viewmodel differs from the model.
			require.Len(t, got.Body, tc.wantBodyLen)
			if tc.wantBodyLen > 0 {
				assert.Equal(t, tc.wantBodyData, got.Body[0].BodyData)
			}

			repoMock.AssertExpectations(t)
		})
	}
}

// ---------------------------------------------------------------------------
// GetFlowProcessPerformance (date validation)
// ---------------------------------------------------------------------------

func TestReportService_GetFlowProcessPerformance(t *testing.T) {
	ctx := context.Background()
	cfg := &bootstrap.Container{}

	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name      string
		start     *time.Time
		end       *time.Time
		setupMock func(repo *mocks.ReportRepository)
		wantErr   bool
		wantMsgs  int // number of validation messages in ServiceDto
		wantLen   int
	}{
		{
			name:     "validation - both dates nil -> 2 messages",
			start:    nil,
			end:      nil,
			wantErr:  true,
			wantMsgs: 2,
		},
		{
			name:     "validation - start nil -> 1 message",
			start:    nil,
			end:      ptrTo(start.Add(24 * time.Hour)),
			wantErr:  true,
			wantMsgs: 1,
		},
		{
			name:     "validation - end nil -> 1 message",
			start:    ptrTo(start),
			end:      nil,
			wantErr:  true,
			wantMsgs: 1,
		},
		{
			name:     "validation - end before start -> 1 message",
			start:    ptrTo(start),
			end:      ptrTo(start.Add(-24 * time.Hour)),
			wantErr:  true,
			wantMsgs: 1,
		},
		{
			name:     "validation - duration more than 5 days -> 1 message",
			start:    ptrTo(start),
			end:      ptrTo(start.Add(5*24*time.Hour + time.Hour)),
			wantErr:  true,
			wantMsgs: 1,
		},
		{
			name:  "success - duration exactly 5 days is allowed",
			start: ptrTo(start),
			end:   ptrTo(start.Add(5 * 24 * time.Hour)),
			setupMock: func(repo *mocks.ReportRepository) {
				repo.On("GetFlowProcessPerformance", ctx,
					mock.AnythingOfType("*model.FlowProcessPerformanceReportQueryModel")).
					Return(&[]model.FlowProcessPerformanceReportModel{{}}, nil).Once()
			},
			wantLen: 1,
		},
		{
			name:  "error - repo returns error",
			start: ptrTo(start),
			end:   ptrTo(start.Add(24 * time.Hour)),
			setupMock: func(repo *mocks.ReportRepository) {
				repo.On("GetFlowProcessPerformance", ctx,
					mock.AnythingOfType("*model.FlowProcessPerformanceReportQueryModel")).
					Return(nil, errors.New("db error")).Once()
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repoMock := mocks.NewReportRepository(t)
			if tc.setupMock != nil {
				tc.setupMock(repoMock)
			}

			svc := &ReportServiceImpl{repository: repoMock, cfg: cfg}

			vms, svcDto, err := svc.GetFlowProcessPerformance(ctx, &viewmodel.FlowProcessPerformanceReportQueryViewModel{
				FilterByAppDateStart: tc.start,
				FilterByAppDateEnd:   tc.end,
			})

			// ServiceDto is always returned, also when validation / repo fails.
			require.NotNil(t, svcDto)

			if tc.wantErr {
				require.Error(t, err)
				assert.Nil(t, vms)
				// NOTE: assumes GetResponseMessages() returns a slice.
				assert.Len(t, svcDto.GetResponseMessages()["error"], tc.wantMsgs)
				repoMock.AssertExpectations(t)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, vms)
			assert.Equal(t, tc.wantLen, len(*vms))
			repoMock.AssertExpectations(t)
		})
	}
}

// ---------------------------------------------------------------------------
// GetVerificationReportCursor (month -> start/end date formatting)
// ---------------------------------------------------------------------------

func TestReportService_GetVerificationReportCursor(t *testing.T) {
	ctx := context.Background()
	cfg := &bootstrap.Container{}

	const rowsPerPage = 10
	const layout = "2006-01-02"

	tests := []struct {
		name          string
		filterByMonth *time.Time
		wantStart     string // empty -> FormatedStartDate must be nil
		wantEnd       string // empty -> FormatedEndDate must be nil
		repoErr       error
	}{
		{
			name:          "month filled - start and end of month",
			filterByMonth: ptrTo(time.Date(2026, time.March, 1, 0, 0, 0, 0, time.Local)),
			wantStart:     "2026-03-01",
			wantEnd:       "2026-03-31",
		},
		{
			name:          "december - does not roll over to next year",
			filterByMonth: ptrTo(time.Date(2026, time.December, 1, 0, 0, 0, 0, time.Local)),
			wantStart:     "2026-12-01",
			wantEnd:       "2026-12-31",
		},
		{
			name:          "february leap year",
			filterByMonth: ptrTo(time.Date(2028, time.February, 1, 0, 0, 0, 0, time.Local)),
			wantStart:     "2028-02-01",
			wantEnd:       "2028-02-29",
		},
		{
			name:          "month nil - dates are not set",
			filterByMonth: nil,
		},
		{
			name:          "error - repo returns error",
			filterByMonth: nil,
			repoErr:       errors.New("db error"),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repoMock := mocks.NewReportRepository(t)

			matcher := mock.MatchedBy(func(q *model.VerificationReportQueryModel) bool {
				if tc.wantStart == "" {
					return q.FormatedStartDate == nil && q.FormatedEndDate == nil
				}
				if q.FormatedStartDate == nil || q.FormatedEndDate == nil {
					return false
				}
				return q.FormatedStartDate.Format(layout) == tc.wantStart &&
					q.FormatedEndDate.Format(layout) == tc.wantEnd &&
					q.FormatedEndDate.Hour() == 23 && q.FormatedEndDate.Minute() == 59
			})

			if tc.repoErr != nil {
				repoMock.On("GetVerificationReportCursor", ctx, matcher, rowsPerPage).
					Return(nil, nil, tc.repoErr).Once()
			} else {
				repoMock.On("GetVerificationReportCursor", ctx, matcher, rowsPerPage).
					Return(&[]model.VerificationReportModel{{}}, &dto.CursorInfo{}, nil).Once()
			}

			svc := &ReportServiceImpl{repository: repoMock, cfg: cfg}

			vms, ci, err := svc.GetVerificationReportCursor(ctx, &viewmodel.VerificationReportQueryViewModel{
				FilterByMonth: tc.filterByMonth,
				RowsPerPage:   rowsPerPage,
			})

			if tc.repoErr != nil {
				require.Error(t, err)
				assert.Nil(t, vms)
				assert.Nil(t, ci)
				repoMock.AssertExpectations(t)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, vms)
			assert.Equal(t, 1, len(*vms))
			assert.NotNil(t, ci)
			repoMock.AssertExpectations(t)
		})
	}
}
