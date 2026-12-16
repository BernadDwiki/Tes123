package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"gitlab.ocbcnisp.com/ocbc/h-lending/squad-digital-lending/ultrons/losbase.git/baselib/dto"
	"gitlab.ocbcnisp.com/ocbc/h-lending/squad-digital-lending/ultrons/losbase.git/bootstrap"
	approvalMocks "gitlab.ocbcnisp.com/ocbc/h-lending/squad-digital-lending/ultrons/losbase.git/src/approval/mocks"
	payrollMocks "gitlab.ocbcnisp.com/ocbc/h-lending/squad-digital-lending/ultrons/losbase.git/src/employeepayroll/mocks"
	"gitlab.ocbcnisp.com/ocbc/h-lending/squad-digital-lending/ultrons/losbase.git/src/employeepayroll/model"
	"gitlab.ocbcnisp.com/ocbc/h-lending/squad-digital-lending/ultrons/losbase.git/src/employeepayroll/viewmodel"
	losCustomerMocks "gitlab.ocbcnisp.com/ocbc/h-lending/squad-digital-lending/ultrons/losbase.git/src/loscustomer/mocks"
)

func TestValidateEmployeePayrolls(t *testing.T) {
	svc := &EmployeePayrollServiceImpl{}
	futureDate := time.Now().AddDate(0, 0, 1).Format("2006-01-02")
	pastDate := time.Now().AddDate(0, 0, -1).Format("2006-01-02")

	tests := []struct {
		name         string
		request      model.EmployeePayrollUploadRqModel
		expectedTags bool
	}{
		{
			name: "success",
			request: model.EmployeePayrollUploadRqModel{
				EmpCifMember:       "123456",
				EmpCifCompany:      "654321",
				EmpFinalIncome:     "10000000",
				EmpMemberName:      "Bernardus",
				EmpIncomeValidDate: futureDate,
			},
			expectedTags: false,
		},
		{
			name: "empty cif member",
			request: model.EmployeePayrollUploadRqModel{
				EmpCifCompany:      "654321",
				EmpFinalIncome:     "10000000",
				EmpMemberName:      "Bernardus",
				EmpIncomeValidDate: futureDate,
			},
			expectedTags: true,
		},
		{
			name: "invalid cif member",
			request: model.EmployeePayrollUploadRqModel{
				EmpCifMember:       "ABC",
				EmpCifCompany:      "654321",
				EmpFinalIncome:     "10000000",
				EmpMemberName:      "Bernardus",
				EmpIncomeValidDate: futureDate,
			},
			expectedTags: true,
		},
		{
			name: "invalid cif company",
			request: model.EmployeePayrollUploadRqModel{
				EmpCifMember:       "123456",
				EmpCifCompany:      "ABC",
				EmpFinalIncome:     "10000000",
				EmpMemberName:      "Bernardus",
				EmpIncomeValidDate: futureDate,
			},
			expectedTags: true,
		},
		{
			name: "invalid final income",
			request: model.EmployeePayrollUploadRqModel{
				EmpCifMember:       "123456",
				EmpCifCompany:      "654321",
				EmpFinalIncome:     "ABC",
				EmpMemberName:      "Bernardus",
				EmpIncomeValidDate: futureDate,
			},
			expectedTags: true,
		},
		{
			name: "invalid member name",
			request: model.EmployeePayrollUploadRqModel{
				EmpCifMember:       "123456",
				EmpCifCompany:      "654321",
				EmpFinalIncome:     "10000000",
				EmpMemberName:      "Bernardus123",
				EmpIncomeValidDate: futureDate,
			},
			expectedTags: true,
		},
		{
			name: "invalid date format",
			request: model.EmployeePayrollUploadRqModel{
				EmpCifMember:       "123456",
				EmpCifCompany:      "654321",
				EmpFinalIncome:     "10000000",
				EmpMemberName:      "Bernardus",
				EmpIncomeValidDate: "19-11-2026",
			},
			expectedTags: true,
		},
		{
			name: "past date",
			request: model.EmployeePayrollUploadRqModel{
				EmpCifMember:       "123456",
				EmpCifCompany:      "654321",
				EmpFinalIncome:     "10000000",
				EmpMemberName:      "Bernardus",
				EmpIncomeValidDate: pastDate,
			},
			expectedTags: true,
		},
		{
			name: "empty cif company",
			request: model.EmployeePayrollUploadRqModel{
				EmpCifMember:       "123456",
				EmpFinalIncome:     "10000000",
				EmpMemberName:      "Bernardus",
				EmpIncomeValidDate: futureDate,
			},
			expectedTags: true,
		},
		{
			name: "empty final income",
			request: model.EmployeePayrollUploadRqModel{
				EmpCifMember:       "123456",
				EmpCifCompany:      "654321",
				EmpMemberName:      "Bernardus",
				EmpIncomeValidDate: futureDate,
			},
			expectedTags: true,
		},
		{
			name: "empty member name",
			request: model.EmployeePayrollUploadRqModel{
				EmpCifMember:       "123456",
				EmpCifCompany:      "654321",
				EmpFinalIncome:     "10000000",
				EmpIncomeValidDate: futureDate,
			},
			expectedTags: true,
		},
		{
			name: "empty income valid date",
			request: model.EmployeePayrollUploadRqModel{
				EmpCifMember:   "123456",
				EmpCifCompany:  "654321",
				EmpFinalIncome: "10000000",
				EmpMemberName:  "Bernardus",
			},
			expectedTags: true,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			svcDto, tags, err := svc.ValidateEmployeePayrolls(
				context.Background(),
				dto.HeaderRequest{},
				tt.request,
			)

			assert.NoError(t, err)
			assert.Equal(t, tt.expectedTags, tags)
			assert.NotNil(t, svcDto)
		})
	}
}

func TestGenerateFileName(t *testing.T) {
	tests := []struct {
		name       string
		uploadTime time.Time
		want       string
	}{
		{
			name:       "success",
			uploadTime: time.Date(2026, time.November, 19, 9, 22, 33, 0, time.UTC),
			want:       "Income_20261119_092233_.csv",
		},
		{
			name:       "single digit values are zero padded",
			uploadTime: time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC),
			want:       "Income_20260102_030405_.csv",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, GenerateFileName(tt.uploadTime))
		})
	}
}

func TestNewEmployeePayrollService(t *testing.T) {
	svc := NewEmployeePayrollService(
		nil,
		nil,
		nil,
		nil,
	)

	assert.NotNil(t, svc)
}

func TestValidateAvailabilityEmployeePayrollsData(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name        string
		setupMock   func(repoMock *payrollMocks.LosEmployeeRepository)
		expectedTag bool
		expectedErr bool
	}{
		{
			name: "repository error",
			setupMock: func(repoMock *payrollMocks.LosEmployeeRepository) {
				repoMock.On(
					"GetEmployeePayrollForValidate",
					mock.Anything,
					"123",
					"456",
				).Return(
					0,
					errors.New("db error"),
				)
			},
			expectedErr: true,
		},
		{
			name: "data not found",
			setupMock: func(repoMock *payrollMocks.LosEmployeeRepository) {
				repoMock.On(
					"GetEmployeePayrollForValidate",
					mock.Anything,
					"123",
					"456",
				).Return(
					0,
					nil,
				)
			},
			expectedTag: true,
		},
		{
			name: "success",
			setupMock: func(repoMock *payrollMocks.LosEmployeeRepository) {
				repoMock.On(
					"GetEmployeePayrollForValidate",
					mock.Anything,
					"123",
					"456",
				).Return(
					1,
					nil,
				)
			},
			expectedTag: false,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			repoMock := payrollMocks.NewLosEmployeeRepository(t)
			svc := &EmployeePayrollServiceImpl{
				repository: repoMock,
			}

			tt.setupMock(repoMock)

			svcDto, tags, err := svc.ValidateAvailabilityEmployeePayrollsData(
				ctx,
				dto.HeaderRequest{},
				"123",
				"456",
			)

			if tt.expectedErr {
				assert.Error(t, err)
				return
			}

			assert.NoError(t, err)
			assert.Equal(t, tt.expectedTag, tags)
			assert.NotNil(t, svcDto)
		})
	}
}

func TestGetEmployeePayrolls(t *testing.T) {
	memberName := "Bernardus"

	tests := []struct {
		name    string
		data    *[]model.EmployeePayroll
		repoErr error
		wantLen int
		wantErr bool
	}{
		{name: "success empty data", data: &[]model.EmployeePayroll{}},
		{name: "success with data", data: &[]model.EmployeePayroll{{MemberName: &memberName}}, wantLen: 1},
		{name: "repository error", repoErr: errors.New("db error"), wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repoMock := payrollMocks.NewLosEmployeeRepository(t)
			svc := &EmployeePayrollServiceImpl{repository: repoMock, cfg: &bootstrap.Container{}}

			repoMock.On("GetEmployeePayrolls", mock.Anything, mock.Anything, mock.Anything).
				Return(tt.data, &dto.PageInfo{}, tt.repoErr)

			result, pageInfo, err := svc.GetEmployeePayrolls(context.Background(), dto.Pagination{}, nil)

			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, result)
				return
			}

			assert.NoError(t, err)
			assert.NotNil(t, pageInfo)
			if assert.NotNil(t, result) {
				assert.Len(t, *result, tt.wantLen)
			}
		})
	}
}

func TestGetEmployeePayrollsUploadFileLog(t *testing.T) {
	tests := []struct {
		name    string
		data    *[]model.EmployeePayrollUploadLogModel
		repoErr error
		wantLen int
		wantErr bool
	}{
		{name: "success empty data", data: &[]model.EmployeePayrollUploadLogModel{}},
		{name: "success with data", data: &[]model.EmployeePayrollUploadLogModel{{}}, wantLen: 1},
		{name: "repository error", repoErr: errors.New("db error"), wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repoMock := payrollMocks.NewLosEmployeeRepository(t)
			svc := &EmployeePayrollServiceImpl{repository: repoMock, cfg: &bootstrap.Container{}}

			repoMock.On("GetEmployeePayrollsUploadFileLog", mock.Anything, mock.Anything).
				Return(tt.data, &dto.PageInfo{}, tt.repoErr)

			result, pageInfo, err := svc.GetEmployeePayrollsUploadFileLog(context.Background(), dto.Pagination{})

			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, result)
				return
			}

			assert.NoError(t, err)
			assert.NotNil(t, pageInfo)
			if assert.NotNil(t, result) {
				assert.Len(t, *result, tt.wantLen)
			}
		})
	}
}

func TestGetEmployeePayrollsUploadFileIncome(t *testing.T) {
	tests := []struct {
		name      string
		id        string
		setupMock func(repo *payrollMocks.LosEmployeeRepository)
		wantLen   int
		wantErr   bool
	}{
		{
			name:      "invalid id",
			id:        "ABC",
			setupMock: func(repo *payrollMocks.LosEmployeeRepository) {},
			wantErr:   true,
		},
		{
			name: "success empty data",
			id:   "123",
			setupMock: func(repo *payrollMocks.LosEmployeeRepository) {
				repo.On("GetEmployeePayrollsUploadFile", mock.Anything, 123).
					Return(&[]model.EmployeePayrollUploadRqModel{}, nil)
			},
		},
		{
			name: "success with data",
			id:   "123",
			setupMock: func(repo *payrollMocks.LosEmployeeRepository) {
				repo.On("GetEmployeePayrollsUploadFile", mock.Anything, 123).
					Return(&[]model.EmployeePayrollUploadRqModel{{EmpMemberName: "Bernardus"}}, nil)
			},
			wantLen: 1,
		},
		{
			name: "repository error",
			id:   "123",
			setupMock: func(repo *payrollMocks.LosEmployeeRepository) {
				repo.On("GetEmployeePayrollsUploadFile", mock.Anything, 123).
					Return(nil, errors.New("db error"))
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repoMock := payrollMocks.NewLosEmployeeRepository(t)
			svc := &EmployeePayrollServiceImpl{repository: repoMock, cfg: &bootstrap.Container{}}
			tt.setupMock(repoMock)

			result, err := svc.GetEmployeePayrollsUploadFileIncome(context.Background(), tt.id)

			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, result)
				return
			}

			assert.NoError(t, err)
			if assert.NotNil(t, result) {
				assert.Len(t, *result, tt.wantLen)
			}
		})
	}
}

func TestSetEmployeePayrollsSetEmployeePayrollsSuccessFile(t *testing.T) {
	type repoType = payrollMocks.LosEmployeeRepository
	type approvalType = approvalMocks.ApprovalService

	data := []model.EmployeePayrollUploadRqModel{
		{
			EmpMemberName:      "Bernardus",
			EmpCifMember:       "123",
			EmpCifCompany:      "456",
			EmpFinalIncome:     "10000000",
			EmpIncomeValidDate: "2099-12-31",
		},
	}

	getData := func(repo *repoType) {
		repo.On("GetEmployeePayrollsSuccessFile", mock.Anything, 123).Return(&data, nil)
	}
	validateApproval := func(approval *approvalType, err error) {
		approval.On("ValidateApproval", mock.Anything, mock.Anything, "GUID123").
			Return(&dto.ServiceDto{}, err)
	}
	saveData := func(repo *repoType, err error) {
		repo.On("SetEmployeePayrollsSuccessFile", mock.Anything, mock.Anything).Return(err)
	}
	updateLog := func(repo *repoType, err error) {
		repo.On("UpdateEmployeePayrollsFileLogStatus", mock.Anything, 123).Return(err)
	}

	tests := []struct {
		name         string
		id           string
		approvalGUID string
		setupMock    func(repo *repoType, approval *approvalType)
		wantErr      bool
	}{
		{
			name:      "invalid id",
			id:        "ABC",
			setupMock: func(repo *repoType, approval *approvalType) {},
			wantErr:   true,
		},
		{
			name: "get data error",
			id:   "123",
			setupMock: func(repo *repoType, approval *approvalType) {
				repo.On("GetEmployeePayrollsSuccessFile", mock.Anything, 123).
					Return(nil, errors.New("db error"))
			},
			wantErr: true,
		},
		{
			name: "send approval error",
			id:   "123",
			setupMock: func(repo *repoType, approval *approvalType) {
				getData(repo)
				approval.On("SendApproval",
					mock.Anything, mock.Anything, mock.Anything, mock.Anything,
					mock.Anything, mock.Anything, mock.Anything, mock.Anything,
					mock.Anything, mock.Anything, mock.Anything,
				).Return(nil, dto.ServiceDto{}, errors.New("approval error"))
			},
			wantErr: true,
		},
		{
			name: "send approval success",
			id:   "123",
			setupMock: func(repo *repoType, approval *approvalType) {
				getData(repo)
				approval.On("SendApproval",
					mock.Anything, mock.Anything, mock.Anything, mock.Anything,
					mock.Anything, mock.Anything, mock.Anything, mock.Anything,
					mock.Anything, mock.Anything, mock.Anything,
				).Return(nil, dto.ServiceDto{}, nil)
				saveData(repo, nil)
				updateLog(repo, nil)
			},
		},
		{
			name:         "validate approval error",
			id:           "123",
			approvalGUID: "GUID123",
			setupMock: func(repo *repoType, approval *approvalType) {
				getData(repo)
				validateApproval(approval, errors.New("approval error"))
			},
			wantErr: true,
		},
		{
			name:         "approval warning still saves",
			id:           "123",
			approvalGUID: "GUID123",
			setupMock: func(repo *repoType, approval *approvalType) {
				getData(repo)
				res := &dto.ServiceDto{}
				res.AddMessage(dto.ServiceMessage{SvcMessageType: dto.Warning, Description: "approval warning"})
				approval.On("ValidateApproval", mock.Anything, mock.Anything, "GUID123").Return(res, nil)
				saveData(repo, nil)
				updateLog(repo, nil)
			},
		},
		{
			name:         "approval validation error",
			id:           "123",
			approvalGUID: "GUID123",
			setupMock: func(repo *repoType, approval *approvalType) {
				getData(repo)
				res := &dto.ServiceDto{}
				res.AddMessage(dto.ServiceMessage{SvcMessageType: dto.Error, Description: "approval validation error"})
				approval.On("ValidateApproval", mock.Anything, mock.Anything, "GUID123").Return(res, nil)
			},
			wantErr: true,
		},
		{
			name:         "save error",
			id:           "123",
			approvalGUID: "GUID123",
			setupMock: func(repo *repoType, approval *approvalType) {
				getData(repo)
				validateApproval(approval, nil)
				saveData(repo, errors.New("save error"))
			},
			wantErr: true,
		},
		{
			name:         "update log error",
			id:           "123",
			approvalGUID: "GUID123",
			setupMock: func(repo *repoType, approval *approvalType) {
				getData(repo)
				validateApproval(approval, nil)
				saveData(repo, nil)
				updateLog(repo, errors.New("update error"))
			},
			wantErr: true,
		},
		{
			name:         "success",
			id:           "123",
			approvalGUID: "GUID123",
			setupMock: func(repo *repoType, approval *approvalType) {
				getData(repo)
				validateApproval(approval, nil)
				saveData(repo, nil)
				updateLog(repo, nil)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repoMock := payrollMocks.NewLosEmployeeRepository(t)
			approvalMock := approvalMocks.NewApprovalService(t)
			svc := &EmployeePayrollServiceImpl{repository: repoMock, approvalService: approvalMock}
			tt.setupMock(repoMock, approvalMock)

			result, svcDto, err := svc.SetEmployeePayrollsSetEmployeePayrollsSuccessFile(
				context.Background(),
				dto.HeaderRequest{ApprovalGUID: tt.approvalGUID},
				tt.id,
			)

			assert.NotNil(t, svcDto)
			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, result)
				return
			}

			assert.NoError(t, err)
			assert.NotNil(t, result)
		})
	}
}

func TestSetEmployeePayrollsUploadFile(t *testing.T) {
	type repoType = payrollMocks.LosEmployeeRepository
	type losType = losCustomerMocks.LosCustomerRepository

	validate := func(repo *repoType, count int, err error) {
		repo.On("GetEmployeePayrollForValidate", mock.Anything, "123", "456").Return(count, err)
	}
	// dipakai oleh semua skenario yang lolos validasi ke repository
	saveFlow := func(repo *repoType, los *losType, count int, saveErr error) {
		validate(repo, count, nil)
		userName := "Bernardus"
		los.On("GetLoginUserName", mock.Anything, "NIK001").Return(&userName, nil)
		repo.On("SetEmployeePayrollsUploadFile", mock.Anything, mock.Anything, mock.Anything).
			Return(saveErr)
	}

	tests := []struct {
		name       string
		income     string
		setupMock  func(repo *repoType, los *losType)
		wantStatus string // kosong = tidak dicek
		wantErr    bool
	}{
		{
			name:   "validate repository error",
			income: "10000",
			setupMock: func(repo *repoType, los *losType) {
				validate(repo, 0, errors.New("db error"))
			},
			wantErr: true,
		},
		{
			name:   "data not found",
			income: "10000000",
			setupMock: func(repo *repoType, los *losType) {
				saveFlow(repo, los, 0, nil)
			},
			wantStatus: "NOT PASSED",
		},
		{
			name:   "success",
			income: "10000000",
			setupMock: func(repo *repoType, los *losType) {
				saveFlow(repo, los, 1, nil)
			},
			wantStatus: "PASSED",
		},
		{
			name:   "save error",
			income: "10000000",
			setupMock: func(repo *repoType, los *losType) {
				saveFlow(repo, los, 1, errors.New("save error"))
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repoMock := payrollMocks.NewLosEmployeeRepository(t)
			losMock := losCustomerMocks.NewLosCustomerRepository(t)
			svc := &EmployeePayrollServiceImpl{repository: repoMock, losCusRepo: losMock}
			tt.setupMock(repoMock, losMock)

			req := []viewmodel.EmployeePayrollUploadRqViewModel{
				{
					EmpCifMember:       "123",
					EmpCifCompany:      "456",
					EmpFinalIncome:     tt.income,
					EmpMemberName:      "Bernardus",
					EmpIncomeValidDate: "2099-12-31",
				},
			}

			result, svcDto, err := svc.SetEmployeePayrollsUploadFile(
				context.Background(), dto.HeaderRequest{}, &req, "NIK001",
			)

			assert.NotNil(t, svcDto)
			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, result)
				return
			}

			assert.NoError(t, err)
			if assert.NotNil(t, result) && tt.wantStatus != "" {
				assert.Len(t, *result, 1)
				assert.Equal(t, tt.wantStatus, (*result)[0].EmpStatusValidation)
			}
		})
	}
}
