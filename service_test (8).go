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

// anyArgs returns n mock.Anything matchers, handy for methods with many parameters.
func anyArgs(n int) []interface{} {
	args := make([]interface{}, n)
	for i := range args {
		args[i] = mock.Anything
	}
	return args
}

// messageDescriptions collects the Description of every message in the ServiceDto.
func messageDescriptions(svcDto *dto.ServiceDto) []string {
	descriptions := []string{}
	for _, m := range svcDto.Messages {
		descriptions = append(descriptions, m.Description)
	}
	return descriptions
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

func TestGenerateFileName(t *testing.T) {
	wib := time.FixedZone("WIB", 7*60*60)

	tests := []struct {
		name         string
		uploadTime   time.Time
		expectedName string
	}{
		{
			name:         "standard time",
			uploadTime:   time.Date(2026, time.November, 19, 9, 22, 33, 0, time.UTC),
			expectedName: "Income_20261119_092233.csv",
		},
		{
			name:         "single digit month and day with midnight time",
			uploadTime:   time.Date(2026, time.January, 5, 0, 0, 0, 0, time.UTC),
			expectedName: "Income_20260105_000000.csv",
		},
		{
			name:         "last second of the year",
			uploadTime:   time.Date(2026, time.December, 31, 23, 59, 59, 0, time.UTC),
			expectedName: "Income_20261231_235959.csv",
		},
		{
			name:         "non UTC location keeps local clock",
			uploadTime:   time.Date(2026, time.November, 19, 23, 30, 0, 0, wib),
			expectedName: "Income_20261119_233000.csv",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expectedName, GenerateFileName(tt.uploadTime))
		})
	}
}

func TestValidateEmployeePayrolls(t *testing.T) {
	svc := &EmployeePayrollServiceImpl{}
	futureDate := time.Now().AddDate(0, 0, 1).Format("2006-01-02")
	pastDate := time.Now().AddDate(0, 0, -1).Format("2006-01-02")

	// newRequest builds a valid request, then lets each case break one field.
	newRequest := func(mutate func(r *model.EmployeePayrollUploadRqModel)) model.EmployeePayrollUploadRqModel {
		r := model.EmployeePayrollUploadRqModel{
			EmpCifMember:       "123456",
			EmpCifCompany:      "654321",
			EmpFinalIncome:     "10000000",
			EmpMemberName:      "Bernardus",
			EmpIncomeValidDate: futureDate,
		}
		if mutate != nil {
			mutate(&r)
		}
		return r
	}

	tests := []struct {
		name            string
		request         model.EmployeePayrollUploadRqModel
		expectedTags    bool
		expectedMessage string // must be present in the messages; empty = no messages expected
	}{
		{
			name:         "success",
			request:      newRequest(nil),
			expectedTags: false,
		},
		{
			name:            "empty cif member",
			request:         newRequest(func(r *model.EmployeePayrollUploadRqModel) { r.EmpCifMember = "" }),
			expectedTags:    true,
			expectedMessage: "EmpCifMember must be provided",
		},
		{
			name:            "invalid cif member",
			request:         newRequest(func(r *model.EmployeePayrollUploadRqModel) { r.EmpCifMember = "ABC" }),
			expectedTags:    true,
			expectedMessage: "EmpCifMember must only contain numbers",
		},
		{
			name:            "empty cif company",
			request:         newRequest(func(r *model.EmployeePayrollUploadRqModel) { r.EmpCifCompany = "" }),
			expectedTags:    true,
			expectedMessage: "EmpCifCompany must be provided",
		},
		{
			name:            "invalid cif company",
			request:         newRequest(func(r *model.EmployeePayrollUploadRqModel) { r.EmpCifCompany = "ABC" }),
			expectedTags:    true,
			expectedMessage: "EmpCifCompany must only contain numbers",
		},
		{
			name:            "empty final income",
			request:         newRequest(func(r *model.EmployeePayrollUploadRqModel) { r.EmpFinalIncome = "" }),
			expectedTags:    true,
			expectedMessage: "EmpFinalIncome must be provided",
		},
		{
			name:            "invalid final income",
			request:         newRequest(func(r *model.EmployeePayrollUploadRqModel) { r.EmpFinalIncome = "ABC" }),
			expectedTags:    true,
			expectedMessage: "EmpFinalIncome must only contain numbers",
		},
		{
			name:            "empty member name",
			request:         newRequest(func(r *model.EmployeePayrollUploadRqModel) { r.EmpMemberName = "" }),
			expectedTags:    true,
			expectedMessage: "EmpMemberName must be provided",
		},
		{
			name:            "invalid member name",
			request:         newRequest(func(r *model.EmployeePayrollUploadRqModel) { r.EmpMemberName = "Bernardus123" }),
			expectedTags:    true,
			expectedMessage: "EmpMemberName must only contain characters",
		},
		{
			name:            "empty income valid date",
			request:         newRequest(func(r *model.EmployeePayrollUploadRqModel) { r.EmpIncomeValidDate = "" }),
			expectedTags:    true,
			expectedMessage: "EmpIncomeValidDate must be provided",
		},
		{
			name:            "invalid date format",
			request:         newRequest(func(r *model.EmployeePayrollUploadRqModel) { r.EmpIncomeValidDate = "19-11-2026" }),
			expectedTags:    true,
			expectedMessage: "EmpIncomeValidDate format is not correct",
		},
		{
			name:            "past date",
			request:         newRequest(func(r *model.EmployeePayrollUploadRqModel) { r.EmpIncomeValidDate = pastDate }),
			expectedTags:    true,
			expectedMessage: "EmpIncomeValidDate cannot be a past day",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svcDto, tags, err := svc.ValidateEmployeePayrolls(
				context.Background(),
				dto.HeaderRequest{},
				tt.request,
			)

			assert.NoError(t, err)
			assert.NotNil(t, svcDto)
			assert.Equal(t, tt.expectedTags, tags)

			if tt.expectedMessage == "" {
				assert.Empty(t, svcDto.Messages)
				return
			}
			assert.Contains(t, messageDescriptions(svcDto), tt.expectedMessage)
		})
	}
}

func TestValidateAvailabilityEmployeePayrollsData(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name            string
		setupMock       func(repoMock *payrollMocks.LosEmployeeRepository)
		expectedTag     bool
		expectedErr     bool
		expectedMessage string
	}{
		{
			name: "repository error",
			setupMock: func(repoMock *payrollMocks.LosEmployeeRepository) {
				repoMock.On("GetEmployeePayrollForValidate", mock.Anything, "123", "456").
					Return(0, errors.New("db error"))
			},
			expectedErr: true,
		},
		{
			name: "data not found",
			setupMock: func(repoMock *payrollMocks.LosEmployeeRepository) {
				repoMock.On("GetEmployeePayrollForValidate", mock.Anything, "123", "456").
					Return(0, nil)
			},
			expectedTag:     true,
			expectedMessage: "Data is not found in database",
		},
		{
			name: "success",
			setupMock: func(repoMock *payrollMocks.LosEmployeeRepository) {
				repoMock.On("GetEmployeePayrollForValidate", mock.Anything, "123", "456").
					Return(1, nil)
			},
			expectedTag: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repoMock := payrollMocks.NewLosEmployeeRepository(t)
			svc := &EmployeePayrollServiceImpl{repository: repoMock}

			tt.setupMock(repoMock)

			svcDto, tags, err := svc.ValidateAvailabilityEmployeePayrollsData(
				ctx,
				dto.HeaderRequest{},
				"123",
				"456",
			)

			assert.NotNil(t, svcDto)

			if tt.expectedErr {
				assert.Error(t, err)
				return
			}

			assert.NoError(t, err)
			assert.Equal(t, tt.expectedTag, tags)

			if tt.expectedMessage == "" {
				assert.Empty(t, svcDto.Messages)
				return
			}
			assert.Contains(t, messageDescriptions(svcDto), tt.expectedMessage)
		})
	}
}

func TestGetEmployeePayrolls(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name        string
		setupMock   func(repoMock *payrollMocks.LosEmployeeRepository)
		expectedLen int
		expectedErr bool
	}{
		{
			name: "success with empty data",
			setupMock: func(repoMock *payrollMocks.LosEmployeeRepository) {
				data := []model.EmployeePayroll{}
				repoMock.On("GetEmployeePayrolls", mock.Anything, mock.Anything, mock.Anything).
					Return(&data, &dto.PageInfo{}, nil)
			},
			expectedLen: 0,
		},
		{
			name: "success with data",
			setupMock: func(repoMock *payrollMocks.LosEmployeeRepository) {
				memberName := "Bernardus"
				data := []model.EmployeePayroll{{MemberName: &memberName}}
				repoMock.On("GetEmployeePayrolls", mock.Anything, mock.Anything, mock.Anything).
					Return(&data, &dto.PageInfo{}, nil)
			},
			expectedLen: 1,
		},
		{
			name: "repository error",
			setupMock: func(repoMock *payrollMocks.LosEmployeeRepository) {
				repoMock.On("GetEmployeePayrolls", mock.Anything, mock.Anything, mock.Anything).
					Return(nil, &dto.PageInfo{}, errors.New("db error"))
			},
			expectedErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repoMock := payrollMocks.NewLosEmployeeRepository(t)
			svc := &EmployeePayrollServiceImpl{
				repository: repoMock,
				cfg:        &bootstrap.Container{},
			}

			tt.setupMock(repoMock)

			result, pageInfo, err := svc.GetEmployeePayrolls(
				ctx,
				dto.Pagination{},
				nil,
			)

			if tt.expectedErr {
				assert.Error(t, err)
				assert.Nil(t, result)
				return
			}

			assert.NoError(t, err)
			assert.NotNil(t, pageInfo)
			if assert.NotNil(t, result) {
				assert.Len(t, *result, tt.expectedLen)
			}
		})
	}
}

func TestGetEmployeePayrollsUploadFileLog(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name        string
		setupMock   func(repoMock *payrollMocks.LosEmployeeRepository)
		expectedLen int
		expectedErr bool
	}{
		{
			name: "success with empty data",
			setupMock: func(repoMock *payrollMocks.LosEmployeeRepository) {
				data := []model.EmployeePayrollUploadLogModel{}
				repoMock.On("GetEmployeePayrollsUploadFileLog", mock.Anything, mock.Anything).
					Return(&data, &dto.PageInfo{}, nil)
			},
			expectedLen: 0,
		},
		{
			name: "success with data",
			setupMock: func(repoMock *payrollMocks.LosEmployeeRepository) {
				data := []model.EmployeePayrollUploadLogModel{{}}
				repoMock.On("GetEmployeePayrollsUploadFileLog", mock.Anything, mock.Anything).
					Return(&data, &dto.PageInfo{}, nil)
			},
			expectedLen: 1,
		},
		{
			name: "repository error",
			setupMock: func(repoMock *payrollMocks.LosEmployeeRepository) {
				repoMock.On("GetEmployeePayrollsUploadFileLog", mock.Anything, mock.Anything).
					Return(nil, &dto.PageInfo{}, errors.New("db error"))
			},
			expectedErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repoMock := payrollMocks.NewLosEmployeeRepository(t)
			svc := &EmployeePayrollServiceImpl{
				repository: repoMock,
				cfg:        &bootstrap.Container{},
			}

			tt.setupMock(repoMock)

			result, pageInfo, err := svc.GetEmployeePayrollsUploadFileLog(
				ctx,
				dto.Pagination{},
			)

			if tt.expectedErr {
				assert.Error(t, err)
				assert.Nil(t, result)
				return
			}

			assert.NoError(t, err)
			assert.NotNil(t, pageInfo)
			if assert.NotNil(t, result) {
				assert.Len(t, *result, tt.expectedLen)
			}
		})
	}
}

func TestGetEmployeePayrollsUploadFileIncome(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name        string
		id          string
		setupMock   func(repoMock *payrollMocks.LosEmployeeRepository) // nil = repository must not be called
		expectedLen int
		expectedErr bool
	}{
		{
			name:        "invalid id",
			id:          "ABC",
			expectedErr: true,
		},
		{
			name: "repository error",
			id:   "123",
			setupMock: func(repoMock *payrollMocks.LosEmployeeRepository) {
				repoMock.On("GetEmployeePayrollsUploadFile", mock.Anything, 123).
					Return(nil, errors.New("db error"))
			},
			expectedErr: true,
		},
		{
			name: "success with empty data",
			id:   "123",
			setupMock: func(repoMock *payrollMocks.LosEmployeeRepository) {
				data := []model.EmployeePayrollUploadRqModel{}
				repoMock.On("GetEmployeePayrollsUploadFile", mock.Anything, 123).
					Return(&data, nil)
			},
			expectedLen: 0,
		},
		{
			name: "success with data",
			id:   "123",
			setupMock: func(repoMock *payrollMocks.LosEmployeeRepository) {
				data := []model.EmployeePayrollUploadRqModel{{EmpMemberName: "Bernardus"}}
				repoMock.On("GetEmployeePayrollsUploadFile", mock.Anything, 123).
					Return(&data, nil)
			},
			expectedLen: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repoMock := payrollMocks.NewLosEmployeeRepository(t)
			svc := &EmployeePayrollServiceImpl{
				repository: repoMock,
				cfg:        &bootstrap.Container{},
			}

			if tt.setupMock != nil {
				tt.setupMock(repoMock)
			}

			result, err := svc.GetEmployeePayrollsUploadFileIncome(ctx, tt.id)

			if tt.expectedErr {
				assert.Error(t, err)
				assert.Nil(t, result)
				return
			}

			assert.NoError(t, err)
			if assert.NotNil(t, result) {
				assert.Len(t, *result, tt.expectedLen)
			}
		})
	}
}

func TestSetEmployeePayrollsUploadFile(t *testing.T) {
	ctx := context.Background()
	userName := "Bernardus"

	newRequest := func(memberName string) []viewmodel.EmployeePayrollUploadRqViewModel {
		return []viewmodel.EmployeePayrollUploadRqViewModel{
			{
				EmpCifMember:       "123",
				EmpCifCompany:      "456",
				EmpFinalIncome:     "10000000",
				EmpMemberName:      memberName,
				EmpIncomeValidDate: "2099-12-31",
			},
		}
	}

	expectValidate := func(repo *payrollMocks.LosEmployeeRepository, total int, err error) {
		repo.On("GetEmployeePayrollForValidate", mock.Anything, "123", "456").Return(total, err)
	}
	expectLogin := func(los *losCustomerMocks.LosCustomerRepository) {
		los.On("GetLoginUserName", mock.Anything, "NIK001").Return(&userName, nil)
	}
	expectSave := func(repo *payrollMocks.LosEmployeeRepository, err error) {
		repo.On("SetEmployeePayrollsUploadFile", mock.Anything, mock.Anything, mock.Anything).Return(err)
	}

	tests := []struct {
		name           string
		request        []viewmodel.EmployeePayrollUploadRqViewModel
		setupMock      func(repo *payrollMocks.LosEmployeeRepository, los *losCustomerMocks.LosCustomerRepository)
		expectedErr    bool
		expectedStatus string
	}{
		{
			name:    "validate repository error",
			request: newRequest("Bernardus"),
			setupMock: func(repo *payrollMocks.LosEmployeeRepository, los *losCustomerMocks.LosCustomerRepository) {
				expectValidate(repo, 0, errors.New("db error"))
			},
			expectedErr: true,
		},
		{
			name:    "save error",
			request: newRequest("Bernardus"),
			setupMock: func(repo *payrollMocks.LosEmployeeRepository, los *losCustomerMocks.LosCustomerRepository) {
				expectValidate(repo, 1, nil)
				expectLogin(los)
				expectSave(repo, errors.New("save error"))
			},
			expectedErr: true,
		},
		{
			name:    "success status passed",
			request: newRequest("Bernardus"),
			setupMock: func(repo *payrollMocks.LosEmployeeRepository, los *losCustomerMocks.LosCustomerRepository) {
				expectValidate(repo, 1, nil)
				expectLogin(los)
				expectSave(repo, nil)
			},
			expectedStatus: "PASSED",
		},
		{
			name:    "status not passed because data not found in database",
			request: newRequest("Bernardus"),
			setupMock: func(repo *payrollMocks.LosEmployeeRepository, los *losCustomerMocks.LosCustomerRepository) {
				expectValidate(repo, 0, nil)
				expectLogin(los)
				expectSave(repo, nil)
			},
			expectedStatus: "NOT PASSED",
		},
		{
			name:    "status not passed because member name is invalid",
			request: newRequest("Bernardus123"),
			setupMock: func(repo *payrollMocks.LosEmployeeRepository, los *losCustomerMocks.LosCustomerRepository) {
				expectValidate(repo, 1, nil)
				expectLogin(los)
				expectSave(repo, nil)
			},
			expectedStatus: "NOT PASSED",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repoMock := payrollMocks.NewLosEmployeeRepository(t)
			losMock := losCustomerMocks.NewLosCustomerRepository(t)
			svc := &EmployeePayrollServiceImpl{
				repository: repoMock,
				losCusRepo: losMock,
				cfg:        &bootstrap.Container{},
			}

			tt.setupMock(repoMock, losMock)

			result, svcDto, err := svc.SetEmployeePayrollsUploadFile(
				ctx,
				dto.HeaderRequest{},
				&tt.request,
				"NIK001",
			)

			assert.NotNil(t, svcDto)

			if tt.expectedErr {
				assert.Error(t, err)
				assert.Nil(t, result)
				return
			}

			assert.NoError(t, err)
			if assert.NotNil(t, result) && assert.Len(t, *result, 1) {
				assert.Equal(t, tt.expectedStatus, (*result)[0].EmpStatusValidation)
			}
		})
	}
}

func TestSetEmployeePayrollsSetEmployeePayrollsSuccessFile(t *testing.T) {
	ctx := context.Background()

	data := []model.EmployeePayrollUploadRqModel{
		{
			EmpMemberName:      "Bernardus",
			EmpCifMember:       "123",
			EmpCifCompany:      "456",
			EmpFinalIncome:     "10000000",
			EmpIncomeValidDate: "2099-12-31",
		},
	}

	warningDto := func() *dto.ServiceDto {
		d := &dto.ServiceDto{}
		d.AddMessage(dto.ServiceMessage{SvcMessageType: dto.Warning, Description: "waiting for approval"})
		return d
	}
	errorDto := func() *dto.ServiceDto {
		d := &dto.ServiceDto{}
		d.AddMessage(dto.ServiceMessage{SvcMessageType: dto.Error, Description: "approval rejected"})
		return d
	}

	expectGetData := func(repo *payrollMocks.LosEmployeeRepository) {
		repo.On("GetEmployeePayrollsSuccessFile", mock.Anything, 123).Return(&data, nil)
	}
	expectValidateApproval := func(approval *approvalMocks.ApprovalService, svcDto *dto.ServiceDto, err error) {
		approval.On("ValidateApproval", mock.Anything, mock.Anything, "GUID123").Return(svcDto, err)
	}

	tests := []struct {
		name         string
		id           string
		approvalGUID string
		setupMock    func(repo *payrollMocks.LosEmployeeRepository, approval *approvalMocks.ApprovalService)
		expectedErr  bool
	}{
		{
			name:        "invalid id",
			id:          "ABC",
			expectedErr: true,
		},
		{
			name: "get data error",
			id:   "123",
			setupMock: func(repo *payrollMocks.LosEmployeeRepository, approval *approvalMocks.ApprovalService) {
				repo.On("GetEmployeePayrollsSuccessFile", mock.Anything, 123).
					Return(nil, errors.New("db error"))
			},
			expectedErr: true,
		},
		{
			name: "send approval error",
			id:   "123",
			setupMock: func(repo *payrollMocks.LosEmployeeRepository, approval *approvalMocks.ApprovalService) {
				expectGetData(repo)
				approval.On("SendApproval", anyArgs(11)...).
					Return(nil, errors.New("approval error"))
			},
			expectedErr: true,
		},
		{
			name: "send approval success and still waiting for approval",
			id:   "123",
			setupMock: func(repo *payrollMocks.LosEmployeeRepository, approval *approvalMocks.ApprovalService) {
				expectGetData(repo)
				approval.On("SendApproval", anyArgs(11)...).
					Return(warningDto(), nil)
				// repository save methods must NOT be called while approval is pending
			},
		},
		{
			name:         "validate approval error",
			id:           "123",
			approvalGUID: "GUID123",
			setupMock: func(repo *payrollMocks.LosEmployeeRepository, approval *approvalMocks.ApprovalService) {
				expectGetData(repo)
				expectValidateApproval(approval, &dto.ServiceDto{}, errors.New("approval error"))
			},
			expectedErr: true,
		},
		{
			name:         "validate approval returns error message",
			id:           "123",
			approvalGUID: "GUID123",
			setupMock: func(repo *payrollMocks.LosEmployeeRepository, approval *approvalMocks.ApprovalService) {
				expectGetData(repo)
				expectValidateApproval(approval, errorDto(), nil)
			},
			expectedErr: true,
		},
		{
			name:         "save error",
			id:           "123",
			approvalGUID: "GUID123",
			setupMock: func(repo *payrollMocks.LosEmployeeRepository, approval *approvalMocks.ApprovalService) {
				expectGetData(repo)
				expectValidateApproval(approval, &dto.ServiceDto{}, nil)
				repo.On("SetEmployeePayrollsSuccessFile", mock.Anything, mock.Anything).
					Return(errors.New("save error"))
			},
			expectedErr: true,
		},
		{
			name:         "update log status error",
			id:           "123",
			approvalGUID: "GUID123",
			setupMock: func(repo *payrollMocks.LosEmployeeRepository, approval *approvalMocks.ApprovalService) {
				expectGetData(repo)
				expectValidateApproval(approval, &dto.ServiceDto{}, nil)
				repo.On("SetEmployeePayrollsSuccessFile", mock.Anything, mock.Anything).Return(nil)
				repo.On("UpdateEmployeePayrollsFileLogStatus", mock.Anything, 123).
					Return(errors.New("update error"))
			},
			expectedErr: true,
		},
		{
			name:         "success",
			id:           "123",
			approvalGUID: "GUID123",
			setupMock: func(repo *payrollMocks.LosEmployeeRepository, approval *approvalMocks.ApprovalService) {
				expectGetData(repo)
				expectValidateApproval(approval, &dto.ServiceDto{}, nil)
				repo.On("SetEmployeePayrollsSuccessFile", mock.Anything, mock.Anything).Return(nil)
				repo.On("UpdateEmployeePayrollsFileLogStatus", mock.Anything, 123).Return(nil)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repoMock := payrollMocks.NewLosEmployeeRepository(t)
			approvalMock := approvalMocks.NewApprovalService(t)
			svc := &EmployeePayrollServiceImpl{
				repository:      repoMock,
				approvalService: approvalMock,
				cfg:             &bootstrap.Container{},
			}

			if tt.setupMock != nil {
				tt.setupMock(repoMock, approvalMock)
			}

			result, svcDto, err := svc.SetEmployeePayrollsSetEmployeePayrollsSuccessFile(
				ctx,
				dto.HeaderRequest{ApprovalGUID: tt.approvalGUID},
				tt.id,
			)

			assert.NotNil(t, svcDto)

			if tt.expectedErr {
				assert.Error(t, err)
				assert.Nil(t, result)
				return
			}

			assert.NoError(t, err)
			if assert.NotNil(t, result) {
				assert.Len(t, *result, 1)
			}
		})
	}
}
