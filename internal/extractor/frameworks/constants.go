package frameworks

// Константы HTTP методов
const (
	httpMethodGET     = "GET"
	httpMethodPOST    = "POST"
	httpMethodPUT     = "PUT"
	httpMethodDELETE  = "DELETE"
	httpMethodPATCH   = "PATCH"
	httpMethodHEAD    = "HEAD"
	httpMethodOPTIONS = "OPTIONS"
	httpMethodANY     = "ANY"
)

// Константы имен фреймворков
const (
	frameworkNetHTTP = "net/http"
	frameworkChi     = "chi"
	frameworkGin     = "gin"
)

// Константы для net/http
const (
	defaultHTTPMethod = httpMethodGET
)

// Константы для Chi - имена методов
const (
	chiMethodGet     = "Get"
	chiMethodPost    = "Post"
	chiMethodPut     = "Put"
	chiMethodDelete  = "Delete"
	chiMethodPatch   = "Patch"
	chiMethodHead    = "Head"
	chiMethodOptions = "Options"
	chiMethodRoute   = "Route"
)

// Константы для Gin - имена методов
const (
	ginMethodGET     = "GET"
	ginMethodPOST    = "POST"
	ginMethodPUT     = "PUT"
	ginMethodDELETE  = "DELETE"
	ginMethodPATCH   = "PATCH"
	ginMethodHEAD    = "HEAD"
	ginMethodOPTIONS = "OPTIONS"
	ginMethodGroup   = "Group"
	ginMethodAny     = "Any"
)

// Константы для проверки аргументов
const (
	minArgsForHandleFunc = 2
	minArgsForRoute      = 2
	minArgsForGroup      = 2
)

// Константы для net/http
const (
	netHTTPHandleFuncName = "HandleFunc"
	netHTTPPackageName     = "http"
	muxPackageName         = "mux"
)

