// Routes for the Automation and Field control pages.

package web

// addAutomationRoutes registers both pages. What the Field control page does is in the version 1 API
// (automationApiRoutes), which the phone app uses too.
func (web *Web) addAutomationRoutes(mux *routeMux) {
	mux.HandleFunc("GET /field_control", web.fieldControlGetHandler)
	mux.HandleFunc("GET /field_control/websocket", web.fieldControlWebsocketHandler)
	mux.HandleFunc("GET /setup/automation", web.automationPageGetHandler)
	mux.HandleFunc("GET /setup/automation/data", web.automationDataHandler)
	mux.HandleFunc("GET /setup/automation/export", web.automationExportHandler)
	mux.HandleFunc("POST /setup/automation/draft", web.jsonOnly(web.automationDraftHandler))
	mux.HandleFunc("POST /setup/automation/dry_run", web.jsonOnly(web.automationDryRunHandler))
	mux.HandleFunc("POST /setup/automation/import", web.jsonOnly(web.automationImportHandler))
	mux.HandleFunc("POST /setup/automation/rehearsal", web.jsonOnly(web.automationRehearsalHandler))
	mux.HandleFunc("POST /setup/automation/save", web.jsonOnly(web.automationChange(web.automationSave)))
	mux.HandleFunc("POST /setup/automation/delete/{kind}", web.jsonOnly(web.automationChange(web.automationDelete)))
	mux.HandleFunc("POST /setup/automation/templates/{id}", web.jsonOnly(web.automationChange(web.automationTemplateAdd)))
}
