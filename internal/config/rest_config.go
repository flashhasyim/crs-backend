package config

import (
	"fmt"

	"log"
	"os"
	"strings"

	"github.com/CRS-Project/crs-backend/db"
	"github.com/CRS-Project/crs-backend/internal/api/controller"
	"github.com/CRS-Project/crs-backend/internal/api/repository"
	"github.com/CRS-Project/crs-backend/internal/api/routes"
	"github.com/CRS-Project/crs-backend/internal/api/service"
	"github.com/CRS-Project/crs-backend/internal/middleware"
	mailer "github.com/CRS-Project/crs-backend/internal/pkg/email"
	"github.com/CRS-Project/crs-backend/internal/pkg/google/oauth"
	myjwt "github.com/CRS-Project/crs-backend/internal/pkg/jwt"
	"github.com/gin-gonic/gin"
)

type RestConfig struct {
	server *gin.Engine
}

func NewRest() RestConfig {
	if err := myjwt.ValidateConfig(); err != nil {
		log.Fatalf("invalid JWT configuration: %v", err)
	}
	if os.Getenv("APP_MODE") == "production" && strings.TrimSpace(os.Getenv("APP_URL")) == "" {
		log.Println("WARNING: APP_URL is not set in production mode; uploaded-file URLs will be relative and may break if the frontend is on a different origin")
	}
	if os.Getenv("APP_MODE") == "production" && strings.TrimSpace(os.Getenv("ALLOWED_ORIGINS")) == "" {
		log.Println("WARNING: ALLOWED_ORIGINS is not set in production mode; all cross-origin browser requests will be blocked by CORS")
	}
	db := db.New()
	app := gin.Default()
	configureTrustedProxies(app)
	middleware := middleware.New(db)
	server := NewRouter(app, middleware)

	var (
		//=========== (PACKAGE) ===========//
		mailerService mailer.Mailer = mailer.New()
		oauthService  oauth.Oauth   = oauth.New()
		// awsS3Service  storage.AwsS3 = storage.NewAwsS3()

		//=========== (REPOSITORY) ===========//
		userRepository                               repository.UserRepository                               = repository.NewUser(db)
		packageRepository                            repository.PackageRepository                            = repository.NewPackage(db)
		userDisciplineRepository                     repository.UserDisciplineRepository                     = repository.NewUserDiscipline(db)
		commentRepository                            repository.CommentRepository                            = repository.NewComment(db)
		documentRepository                           repository.DocumentRepository                           = repository.NewDocument(db)
		disciplineGroupRepository                    repository.DisciplineGroupRepository                    = repository.NewDisciplineGroup(db)
		disciplineGroupConsolidatorRepository        repository.DisciplineGroupConsolidatorRepository        = repository.NewDisciplineGroupConsolidator(db)
		disciplineListDocumentRepository             repository.DisciplineListDocumentRepository             = repository.NewDisciplineListDocument(db)
		disciplineListDocumentConsolidatorRepository repository.DisciplineListDocumentConsolidatorRepository = repository.NewDisciplineListDocumentConsolidator(db)
		statisticRepository                          repository.StatisticRepository                          = repository.NewStatistic(db)

		//=========== (SERVICE) ===========//
		authService                   service.AuthService                   = service.NewAuth(userRepository, mailerService, oauthService, db)
		userService                   service.UserService                   = service.NewUser(userRepository, userDisciplineRepository, disciplineGroupConsolidatorRepository, disciplineListDocumentConsolidatorRepository, packageRepository, db)
		userDisciplineService         service.UserDisciplineService         = service.NewUserDiscipline(userDisciplineRepository, db)
		documentService               service.DocumentService               = service.NewDocument(documentRepository, disciplineListDocumentRepository, packageRepository, userRepository, db)
		commentService                service.CommentService                = service.NewComment(commentRepository, documentRepository, disciplineListDocumentRepository, userRepository, db)
		disciplineGroupService        service.DisciplineGroupService        = service.NewDisciplineGroup(disciplineGroupRepository, disciplineGroupConsolidatorRepository, disciplineListDocumentRepository, disciplineListDocumentConsolidatorRepository, packageRepository, commentRepository, userRepository, userDisciplineRepository, db)
		disciplineListDocumentService service.DisciplineListDocumentService = service.NewDisciplineListDocument(disciplineListDocumentRepository, disciplineGroupRepository, disciplineGroupConsolidatorRepository, disciplineListDocumentConsolidatorRepository, commentRepository, packageRepository, documentRepository, userRepository, userDisciplineRepository, db)
		statisticService              service.StatisticService              = service.NewStatistic(statisticRepository, commentRepository, documentRepository, disciplineListDocumentRepository, userRepository, db)
		packageService                service.PackageService                = service.NewPackage(packageRepository, userRepository, disciplineGroupService, db)

		//=========== (CONTROLLER) ===========//
		authController                   controller.AuthController                   = controller.NewAuth(authService)
		packageController                controller.PackageController                = controller.NewPackage(packageService)
		userController                   controller.UserController                   = controller.NewUser(userService)
		userDisciplineController         controller.UserDisciplineController         = controller.NewUserDiscipline(userDisciplineService)
		documentController               controller.DocumentController               = controller.NewDocument(documentService)
		commentController                controller.CommentController                = controller.NewComment(commentService)
		disciplineGroupController        controller.DisciplineGroupController        = controller.NewDisciplineGroup(disciplineGroupService)
		disciplineListDocumentController controller.DisciplineListDocumentController = controller.NewDisciplineListDocument(disciplineListDocumentService)
		statisticController              controller.StatisticController              = controller.NewStatistic(statisticService)
	)

	// Register all routes
	routes.Auth(server, authController, middleware)
	routes.User(server, userController, middleware)
	routes.Package(server, packageController, middleware)
	routes.UserDiscipline(server, userDisciplineController, middleware)
	routes.Document(server, documentController, middleware)
	routes.DisciplineGroup(server, disciplineGroupController, middleware)
	routes.DisciplineListDocument(server, disciplineListDocumentController, middleware)
	routes.Comment(server, commentController, middleware)
	routes.Statistic(server, statisticController, middleware)

	return RestConfig{
		server: server,
	}
}

// configureTrustedProxies controls which upstream hops gin will believe when
// it derives the client IP from X-Forwarded-For. By default gin trusts every
// proxy, so a client can forge X-Forwarded-For and defeat the per-IP login
// rate limit. TRUSTED_PROXIES is a comma-separated list of proxy IPs/CIDRs
// (e.g. the reverse proxy's address or subnet); when empty, no forwarding
// headers are trusted and the direct peer address is used.
func configureTrustedProxies(app *gin.Engine) {
	raw := strings.TrimSpace(os.Getenv("TRUSTED_PROXIES"))
	if raw == "" {
		if err := app.SetTrustedProxies(nil); err != nil {
			log.Fatalf("failed to configure trusted proxies: %v", err)
		}
		return
	}

	var proxies []string
	for _, p := range strings.Split(raw, ",") {
		if p = strings.TrimSpace(p); p != "" {
			proxies = append(proxies, p)
		}
	}
	if err := app.SetTrustedProxies(proxies); err != nil {
		log.Fatalf("failed to configure trusted proxies: %v", err)
	}
}

func (ap *RestConfig) Start() {
	port := os.Getenv("APP_PORT")
	host := os.Getenv("APP_HOST")
	if port == "" {
		port = "8080"
	}

	serve := fmt.Sprintf("%s:%s", host, port)
	if err := ap.server.Run(serve); err != nil {
		log.Panicf("failed to start server: %s", err)
	}
	log.Println("server start on port ", serve)
}
