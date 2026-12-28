package service

import (
	"bytes"
	"context"
	"net/http"

	"github.com/CRS-Project/crs-backend/internal/api/repository"
	"github.com/CRS-Project/crs-backend/internal/dto"
	"github.com/CRS-Project/crs-backend/internal/entity"
	myerror "github.com/CRS-Project/crs-backend/internal/pkg/error"
	"github.com/CRS-Project/crs-backend/internal/pkg/meta"
	mypdf "github.com/CRS-Project/crs-backend/internal/pkg/pdf"
	"gorm.io/gorm"
)

type (
	PackageService interface {
		CreatePackage(ctx context.Context, req dto.CreatePackageRequest) (dto.PackageInfo, error)
		GetByID(ctx context.Context, id string) (dto.PackageInfo, error)
		GetAll(ctx context.Context, userId string, metaReq meta.Meta) ([]dto.PackageInfo, meta.Meta, error)
		GetAllByUser(ctx context.Context, userId string) ([]dto.PackageInfo, error)
		UpdatePackage(ctx context.Context, req dto.UpdatePackageRequest) (dto.PackageInfo, error)
		DeletePackage(ctx context.Context, id string) error
		GeneratePDF(ctx context.Context, userId, id string) (*bytes.Buffer, string, error)
		GenerateExcel(ctx context.Context, userId, id string) (*bytes.Buffer, string, error)
	}

	packageService struct {
		packageRepository      repository.PackageRepository
		userRepository         repository.UserRepository
		disciplineGroupService DisciplineGroupService
		db                     *gorm.DB
	}
)

func NewPackage(packageRepository repository.PackageRepository,
	userRepository repository.UserRepository,
	disciplineGroupService DisciplineGroupService,
	db *gorm.DB) PackageService {
	return &packageService{
		packageRepository:      packageRepository,
		userRepository:         userRepository,
		disciplineGroupService: disciplineGroupService,
		db:                     db,
	}
}

func (s *packageService) CreatePackage(ctx context.Context, req dto.CreatePackageRequest) (dto.PackageInfo, error) {
	_, err := s.packageRepository.GetByName(ctx, nil, req.Name)
	if err == nil {
		return dto.PackageInfo{}, myerror.New("package with this name already exists", http.StatusConflict)
	}

	pkgCreation := entity.Package{
		Name: req.Name,
	}

	pkgResult, err := s.packageRepository.Create(ctx, nil, pkgCreation)
	if err != nil {
		return dto.PackageInfo{}, err
	}

	return pkgResult.ToInfo(), nil
}

func (s *packageService) GetByID(ctx context.Context, id string) (dto.PackageInfo, error) {
	pkg, err := s.packageRepository.GetByID(ctx, nil, id)
	if err != nil {
		return dto.PackageInfo{}, err
	}

	return pkg.ToInfo(), nil
}

func (s *packageService) GetAll(ctx context.Context, userId string, metaReq meta.Meta) ([]dto.PackageInfo, meta.Meta, error) {
	// A package-scoped user (contractor/reviewer) may only see their own
	// package; only a SUPER ADMIN (nil PackageID) gets the full list. This
	// keeps the package list consistent with every other scoped collection.
	user, err := s.userRepository.GetById(ctx, nil, userId)
	if err != nil {
		return nil, meta.Meta{}, err
	}

	if user.PackageID != nil {
		pkg, err := s.packageRepository.GetByID(ctx, nil, user.PackageID.String())
		if err != nil {
			return nil, meta.Meta{}, err
		}
		return []dto.PackageInfo{pkg.ToInfo()}, metaReq, nil
	}

	pkgs, metaRes, err := s.packageRepository.GetAll(ctx, nil, metaReq)
	if err != nil {
		return nil, meta.Meta{}, err
	}

	var pkgInfos []dto.PackageInfo
	for _, pkg := range pkgs {
		pkgInfos = append(pkgInfos, pkg.ToInfo())
	}

	return pkgInfos, metaRes, nil
}

func (s *packageService) GetAllByUser(ctx context.Context, userId string) ([]dto.PackageInfo, error) {
	user, err := s.userRepository.GetById(ctx, nil, userId)
	if err != nil {
		return nil, err
	}

	pkgs, err := s.packageRepository.GetAllNoPag(ctx, nil)
	if err != nil {
		return nil, err
	}

	if user.PackageID != nil {
		pkg, err := s.packageRepository.GetByID(ctx, nil, user.PackageID.String())
		if err != nil {
			return nil, err
		}

		pkgs = []entity.Package{
			pkg,
		}
	}

	var pkgInfos []dto.PackageInfo
	for _, pkg := range pkgs {
		pkgInfos = append(pkgInfos, pkg.ToInfo())
	}

	return pkgInfos, nil
}

func (s *packageService) UpdatePackage(ctx context.Context, req dto.UpdatePackageRequest) (dto.PackageInfo, error) {
	pkg, err := s.packageRepository.GetByID(ctx, nil, req.ID)
	if err != nil {
		return dto.PackageInfo{}, err
	}
	pkg.Name = req.Name

	pkg, err = s.packageRepository.Update(ctx, nil, pkg)
	if err != nil {
		return dto.PackageInfo{}, err
	}

	return pkg.ToInfo(), nil
}

func (s *packageService) DeletePackage(ctx context.Context, id string) error {
	pkg, err := s.packageRepository.GetByID(ctx, nil, id)
	if err != nil {
		return err
	}

	if err = s.packageRepository.Delete(ctx, nil, pkg); err != nil {
		return err
	}

	return nil
}

func (s *packageService) GeneratePDF(ctx context.Context, userId, id string) (*bytes.Buffer, string, error) {
	if err := s.checkPackageAccess(ctx, userId, id); err != nil {
		return nil, "", err
	}

	data, err := s.packageRepository.GetByID(ctx, nil, id, "DisciplineGroups.Package", "DisciplineGroups.DisciplineGroupConsolidators.User", "DisciplineGroups.DisciplineListDocuments.Comments.CommentReplies", "DisciplineGroups.DisciplineListDocuments.Comments.User", "DisciplineGroups.DisciplineListDocuments.Document")
	if err != nil {
		return nil, "", err
	}

	contractor, err := s.userRepository.GetContractorByPackage(ctx, nil, id, "Package")
	if err != nil {
		return nil, "", err
	}

	var requestData []mypdf.GenerateRequestData
	for _, aocg := range data.DisciplineGroups {
		generateData := s.disciplineGroupService.ConstructGeneratePDF(aocg, contractor)
		requestData = append(requestData, generateData...)
	}

	pdfBuffer, filename, err := mypdf.Generate(requestData)
	if err != nil {
		return nil, "", err
	}

	return pdfBuffer, filename, nil
}

func (s *packageService) GenerateExcel(ctx context.Context, userId, id string) (*bytes.Buffer, string, error) {
	if err := s.checkPackageAccess(ctx, userId, id); err != nil {
		return nil, "", err
	}

	data, err := s.packageRepository.GetByID(ctx, nil, id, "DisciplineGroups.Package", "DisciplineGroups.DisciplineGroupConsolidators.User", "DisciplineGroups.DisciplineListDocuments.Comments.CommentReplies", "DisciplineGroups.DisciplineListDocuments.Comments.User", "DisciplineGroups.DisciplineListDocuments.Document")
	if err != nil {
		return nil, "", err
	}

	contractor, err := s.userRepository.GetContractorByPackage(ctx, nil, id, "Package")
	if err != nil {
		return nil, "", err
	}

	var requestData []mypdf.GenerateRequestData
	for _, aocg := range data.DisciplineGroups {
		generateData := s.disciplineGroupService.ConstructGeneratePDF(aocg, contractor)
		requestData = append(requestData, generateData...)
	}

	excelBuffer, filename, err := mypdf.GenerateExcel(requestData)
	if err != nil {
		return nil, "", err
	}

	return excelBuffer, filename, nil
}

// checkPackageAccess rejects users whose own package differs from the
// requested package id. A nil PackageID (SUPER ADMIN) has access to all
// packages.
func (s *packageService) checkPackageAccess(ctx context.Context, userId, packageId string) error {
	user, err := s.userRepository.GetById(ctx, nil, userId)
	if err != nil {
		return err
	}

	if user.PackageID != nil && user.PackageID.String() != packageId {
		return myerror.New("you don't have permission for this package", http.StatusUnauthorized)
	}

	return nil
}
