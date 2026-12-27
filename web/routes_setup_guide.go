// Routes for the guide for a new field.

package web

func (web *Web) addSetupGuideRoutes(mux *routeMux) {
	mux.HandleFunc("GET "+setupGuidePath, web.setupGuideGetHandler)
	mux.HandleFunc("GET "+setupGuidePath+"/state", web.setupGuideStateHandler)
	mux.HandleFunc("POST "+setupGuidePath+"/name", web.setupGuideNamePostHandler)
	mux.HandleFunc("POST "+setupGuidePath+"/change", web.jsonOnly(web.setupGuideChangeHandler))
}
