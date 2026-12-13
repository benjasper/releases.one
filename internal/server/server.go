package server

import (
	"bytes"
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"text/template"
	"time"

	"connectrpc.com/authn"
	"connectrpc.com/grpcreflect"
	"github.com/benjasper/releases.one/internal/config"
	"github.com/benjasper/releases.one/internal/gen/api/v1/apiv1connect"
	"github.com/benjasper/releases.one/internal/github"
	"github.com/benjasper/releases.one/internal/repository"
	"github.com/benjasper/releases.one/internal/server/services"
	"github.com/go-co-op/gocron/v2"
	"github.com/google/uuid"
	"github.com/gorilla/feeds"
	"github.com/olivere/vite"
	"github.com/rs/cors"
	"golang.org/x/net/http2"
	"golang.org/x/net/http2/h2c"
	"golang.org/x/oauth2"
)

type FeedType string

var (
	AtomFeedType FeedType = "application/atom+xml"
	RssFeedType  FeedType = "application/rss+xml"
)

const githubFaviconPNGURL = "https://github.githubassets.com/favicons/favicon.png"

//go:embed assets/favicon.svg
var faviconSVG []byte

//go:embed assets/favicon.png
var faviconPNG []byte

//go:embed assets/favicon.ico
var faviconICO []byte

type Server struct {
	config            *config.Config
	repository        *repository.Queries
	syncService       *services.SyncService
	githubOAuthConfig *oauth2.Config
	baseURL           *url.URL
	distFS            *fs.FS
	indexHTML         []byte
}

func NewServer(config *config.Config, repository *repository.Queries, githubOAuthConfig *oauth2.Config, baseURL *url.URL, distFS *fs.FS, indexHTML []byte) *Server {
	return &Server{
		config:            config,
		repository:        repository,
		githubOAuthConfig: githubOAuthConfig,
		syncService:       services.NewSyncService(repository, githubOAuthConfig),
		baseURL:           baseURL,
		distFS:            distFS,
		indexHTML:         indexHTML,
	}
}

// Start runs the server
func (s *Server) Start() {
	rpcServer := NewRpcServer(s.config, s.repository, s.syncService, s.baseURL)
	mux := http.NewServeMux()

	middleware := authn.NewMiddleware(func(ctx context.Context, req *http.Request) (any, error) {
		rawToken, _ := authn.BearerToken(req)

		if rawToken == "" {
			cookies := req.CookiesNamed("access_token")
			if len(cookies) == 0 {
				return nil, authn.Errorf("missing authorization")
			}

			rawToken = cookies[0].Value
		}

		userID, err := validateAccessTokenClaims(rawToken, []byte(s.config.JWTSecret))
		if err != nil {
			slog.Error(fmt.Sprintf("Invalid access token: %s", err.Error()))
			return nil, authn.Errorf("invalid token")
		}

		return userID, nil
	})

	path, handler := apiv1connect.NewApiServiceHandler(rpcServer)
	mux.Handle(path, middleware.Wrap(handler))

	path, handler = apiv1connect.NewAuthServiceHandler(rpcServer)
	mux.Handle(path, handler)

	// TODO: Disable reflection when in production
	reflector := grpcreflect.NewStaticReflector(
		apiv1connect.ApiServiceName,
		apiv1connect.AuthServiceName,
	)
	mux.Handle(grpcreflect.NewHandlerV1(reflector))
	// Many tools still expect the older version of the server reflection API, so
	// most servers should mount both handlers.
	mux.Handle(grpcreflect.NewHandlerV1Alpha(reflector))

	mux.HandleFunc("/api/login/github", s.GetLoginWithGithub)
	mux.HandleFunc("/api/github", s.GetLoginWithGithubCallback)
	mux.HandleFunc("/atom/{userID}", func(w http.ResponseWriter, r *http.Request) {
		s.GetFeed(w, r, AtomFeedType)
	})
	mux.HandleFunc("/rss/{userID}", func(w http.ResponseWriter, r *http.Request) {
		s.GetFeed(w, r, RssFeedType)
	})

	indexHtml, err := s.CreateViteTemplate()
	if err != nil {
		panic(err)
	}

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Write(indexHtml.Bytes())
	})
	mux.Handle("/assets/", http.FileServerFS(*s.distFS))
	mux.HandleFunc("/favicon.svg", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.Write(faviconSVG)
	})
	mux.HandleFunc("/favicon.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.Write(faviconPNG)
	})
	mux.HandleFunc("/favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/x-icon")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.Write(faviconICO)
	})

	s.ScheduleJobs()

	// TODO: Make origin configurable
	corsConfig := cors.New(cors.Options{
		AllowedOrigins:   []string{"http://localhost:3000"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE"},
		AllowedHeaders:   []string{"*"},
		AllowCredentials: true,
	})
	corsHandledMux := corsConfig.Handler(mux)

	port := os.Getenv("PORT")
	if port == "" {
		port = "80"
	}

	slog.Info(fmt.Sprintf("Starting server on port %s", port))
	http.ListenAndServe(fmt.Sprintf(":%s", port), h2c.NewHandler(corsHandledMux, &http2.Server{}))
}

func (s *Server) CreateViteTemplate() (*bytes.Buffer, error) {
	viteConfig := vite.Config{
		FS:           os.DirFS("frontend/src"), // required: Vite build output
		IsDev:        true,                     // required: true or false
		ViteURL:      "http://localhost:3000",  // optional: defaults to this
		ViteEntry:    "src/index.tsx",          // optional: dependent on your frontend stack
		ViteTemplate: vite.SolidTs,
	}

	if s.config.IsProduction {
		viteConfig = vite.Config{
			FS:    *s.distFS, // required: Vite build output
			IsDev: false,     // required: true or false
		}
	}

	viteFragment, err := vite.HTMLFragment(viteConfig)
	if err != nil {
		panic(err)
	}

	indexHtml := bytes.NewBuffer([]byte{})
	t := template.Must(template.New("name").Parse(string(s.indexHTML)))
	pageData := map[string]interface{}{
		"Vite": viteFragment,
	}

	err = t.Execute(indexHtml, pageData)
	if err != nil {
		panic(err)
	}

	return indexHtml, nil
}

func (s *Server) ScheduleJobs() {
	scheduler, err := gocron.NewScheduler()
	if err != nil {
		log.Fatal(err)
	}

	syncCron := os.Getenv("SYNC_CRON")
	if syncCron == "" {
		syncCron = "*/5 * * * *"
	}

	_, err = scheduler.NewJob(gocron.CronJob(syncCron, false), gocron.NewTask(func(s *Server) {
		interval := s.config.UserSyncInterval
		if interval == 0 {
			interval = 8
		}

		staleBefore := time.Now().Add(time.Hour * -time.Duration(interval))
		users, err := s.repository.GetUsersInNeedOfAnUpdate(context.Background(), repository.GetUsersInNeedOfAnUpdateParams{
			LastSyncedAt: staleBefore,
			Limit:        100, // How many users to sync at a time
		})
		if err != nil {
			slog.Error(fmt.Sprintf("Failed to fetch users in need of an update: %s", err.Error()))
			return
		}
		slog.Info(fmt.Sprintf("Found %d user(s) in need of an update", len(users)))

		for _, user := range users {
			ctx, cancel := context.WithTimeoutCause(context.Background(), time.Minute*5, errors.New("syncing user took too long"))
			err = s.syncService.SyncUser(ctx, user.ID, staleBefore)
			cancel()
			if err != nil && !errors.Is(err, services.ErrGithubTokenInvalid) {
				slog.Error(fmt.Sprintf("Failed to sync user %s: %s", user.Username, err.Error()))
			}
		}
	}, s), gocron.WithSingletonMode(gocron.LimitModeReschedule))
	if err != nil {
		log.Fatal(err)
	}
	scheduler.Start()
}

func (s *Server) GetLoginWithGithub(w http.ResponseWriter, r *http.Request) {
	url := s.githubOAuthConfig.AuthCodeURL("state", oauth2.AccessTypeOffline)
	http.Redirect(w, r, url, http.StatusFound)
}

func (s *Server) GetLoginWithGithubCallback(w http.ResponseWriter, r *http.Request) {
	// TODO: Verify state
	code := r.URL.Query().Get("code")

	token, err := s.githubOAuthConfig.Exchange(context.Background(), code)
	if err != nil {
		http.Error(w, "Failed to exchange token: "+err.Error(), http.StatusInternalServerError)
		return
	}

	githubService, newToken, err := github.NewGitHubService(r.Context(), s.githubOAuthConfig, token)
	if err != nil {
		slog.Error(fmt.Sprintf("problem with token: %s", err))
		http.Error(w, "Problem with token", http.StatusInternalServerError)
		return
	}

	if newToken != nil {
		log.Fatalf("this should not happen, because the token we receive should be new")
	}

	githubUser, err := githubService.GetUserData(r.Context())
	if err != nil {
		http.Error(w, "Failed to retrieve user data: "+err.Error(), http.StatusInternalServerError)
		return
	}

	user, err := s.repository.GetUserByGitHubID(r.Context(), githubUser.ID)
	if err != nil && errors.Is(err, sql.ErrNoRows) {
		slog.Info("No user found, creating new user", "username", githubUser.Login)
		_, err = s.repository.CreateUser(r.Context(), repository.CreateUserParams{
			GithubID:     githubUser.ID,
			Username:     githubUser.Login,
			GithubToken:  repository.GitHubToken(*token),
			LastSyncedAt: time.UnixMicro(0),
			IsPublic:     false,
			IsOnboarded:  false,
			PublicID:     uuid.NewString(),
		})
		if err != nil {
			http.Error(w, "Failed to create user: "+err.Error(), http.StatusInternalServerError)
			return
		}

		user, err = s.repository.GetUserByGitHubID(r.Context(), githubUser.ID)
		if err != nil {
			http.Error(w, "Failed to retrieve user: "+err.Error(), http.StatusInternalServerError)
			return
		}
	} else if err != nil {
		http.Error(w, "Failed to retrieve user: "+err.Error(), http.StatusInternalServerError)
		return
	}

	err = s.repository.UpdateUserToken(r.Context(), repository.UpdateUserTokenParams{
		ID:          user.ID,
		GithubToken: repository.GitHubToken(*token),
	})
	if err != nil {
		slog.Error(fmt.Sprintf("Failed to update user: %s", err.Error()))
		http.Error(w, "Failed to update user: "+err.Error(), http.StatusInternalServerError)
		return
	}

	accessToken, refreshToken, accessTokenExpiresAt, refreshTokenExpiresAt, err := GenerateTokens(&user, []byte(s.config.JWTSecret))
	if err != nil {
		slog.Error(fmt.Sprintf("Failed to generate tokens: %s", err.Error()))
		http.Error(w, "Failed to generate tokens", http.StatusInternalServerError)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "access_token",
		Value:    accessToken,
		HttpOnly: true,
		Secure:   true,
		Domain:   s.baseURL.Hostname(),
		SameSite: http.SameSiteNoneMode,
		Path:     "/",
		Expires:  *accessTokenExpiresAt,
	})

	http.SetCookie(w, &http.Cookie{
		Name:     "refresh_token",
		Value:    refreshToken,
		HttpOnly: true,
		Secure:   true,
		Domain:   s.baseURL.Hostname(),
		SameSite: http.SameSiteNoneMode,
		Path:     "/",
		Expires:  *refreshTokenExpiresAt,
	})

	loginSuccessRedirectURL := os.Getenv("LOGIN_SUCCESS_REDIRECT_URL")
	if loginSuccessRedirectURL == "" {
		loginSuccessRedirectURL = "/"
	}

	u, err := url.Parse(loginSuccessRedirectURL)
	if err != nil {
		http.Error(w, "Failed to parse login success redirect URL: "+err.Error(), http.StatusInternalServerError)
		return
	}

	query := u.Query()
	query.Add("access_token_expires_at", accessTokenExpiresAt.Format(time.RFC3339))
	u.RawQuery = query.Encode()

	http.Redirect(w, r, u.String(), http.StatusFound)
}

func (s *Server) GetFeed(w http.ResponseWriter, r *http.Request, feedType FeedType) {
	userID := r.PathValue("userID")
	prereleaseString := r.URL.Query().Get("prerelease")
	starTypeString := r.URL.Query().Get("starType")

	prerelase, err := strconv.ParseBool(prereleaseString)
	if err != nil {
		prerelase = true
	}
	optionalPrerelease := sql.NullBool{Bool: prerelase, Valid: !prerelase}

	optionalStarType := sql.NullInt16{Int16: 0, Valid: false}
	if starTypeString != "" {
		starType, err := strconv.ParseInt(starTypeString, 10, 16)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte("Star type must be 0 or 1"))
			return
		}

		if starType != 0 && starType != 1 {
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte("Star type must be 0 or 1"))
			return
		}

		optionalStarType = sql.NullInt16{Int16: int16(starType), Valid: true}
	}

	optionalListID := sql.NullInt32{Int32: 0, Valid: false}
	if listString := r.URL.Query().Get("list"); listString != "" {
		listID, err := strconv.ParseInt(listString, 10, 32)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte("List must be a valid list id"))
			return
		}

		optionalListID = sql.NullInt32{Int32: int32(listID), Valid: true}
	}

	user, err := s.repository.GetUserByPublicID(r.Context(), userID)
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte("User not found"))
		return
	}

	if !user.IsPublic {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	releases, err := s.repository.GetReleasesForUser(r.Context(), repository.GetReleasesForUserParams{
		UserID:       user.ID,
		IsPrerelease: optionalPrerelease,
		StarType:     optionalStarType,
		ListID:       optionalListID,
	})
	if err != nil {
		http.Error(w, "Failed to retrieve releases: "+err.Error(), http.StatusInternalServerError)
		return
	}

	feed := &feeds.Feed{
		Title:       "GitHub Releases",
		Link:        &feeds.Link{Href: "https://releases.one"},
		Description: "A list of all the releases for all of your starred GitHub repositories",
		Updated:     user.LastSyncedAt,
		Image: &feeds.Image{
			Url:   githubFaviconPNGURL,
			Title: "GitHub Releases",
			Link:  "https://releases.one",
		},
	}

	if user.GithubTokenInvalidAt.Valid {
		invalidAt := user.GithubTokenInvalidAt.Time
		if invalidAt.After(feed.Updated) {
			feed.Updated = invalidAt
		}

		feed.Add(&feeds.Item{
			// Stable per invalidation so feed readers show it once, and again if the token breaks another time
			Id:          fmt.Sprintf("releases.one-reauth-%s-%d", user.PublicID, invalidAt.Unix()),
			Title:       "Log in to releases.one again to keep this feed updated",
			Link:        &feeds.Link{Href: s.baseURL.JoinPath("api", "login", "github").String()},
			Description: "releases.one lost access to your GitHub account, so this feed has stopped receiving new releases. Log in again to resume updates.",
			Created:     invalidAt,
		})
	}

	for _, release := range releases {
		feedItem := &feeds.Item{
			Id:          fmt.Sprintf("releases.one-%s-%s", release.RepositoryGithubID.String, release.GithubID),
			Title:       fmt.Sprintf("%s: %s", release.RepositoryName.String, release.Name),
			Link:        &feeds.Link{Href: release.Url},
			Description: release.DescriptionShort,
			Content:     release.Description,
			Created:     release.ReleasedAt,
		}

		if release.ImageUrl.Valid {
			feedItem.Enclosure = &feeds.Enclosure{
				Url:  release.ImageUrl.String,
				Type: "image/png",
				// Length: strconv.Itoa(int(release.ImageSize.Int32)),
			}
		}

		if release.Author.Valid {
			feedItem.Author = &feeds.Author{Name: release.Author.String}
		}

		feed.Add(feedItem)
	}

	responseBody, err := renderFeed(feed, feedType)
	if err != nil {
		http.Error(w, "Failed to render feed: "+err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", string(feedType))
	w.Write([]byte(responseBody))
}

func renderFeed(feed *feeds.Feed, feedType FeedType) (string, error) {
	if feedType == RssFeedType {
		return feed.ToRss()
	}

	atomFeed := (&feeds.Atom{Feed: feed}).AtomFeed()
	if feed.Image != nil {
		atomFeed.Icon = feed.Image.Url
	}

	return feeds.ToXML(atomFeed)
}
