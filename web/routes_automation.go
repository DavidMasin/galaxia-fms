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
	mux.HandleFunc("POST /setup/automation/draft", jsonOnly(web.automationDraftHandler))
	mux.HandleFunc("POST /setup/automation/dry_run", jsonOnly(web.automationDryRunHandler))
	mux.HandleFunc("POST /setup/automation/import", jsonOnly(web.automationImportHandler))
	mux.HandleFunc("POST /setup/automation/rehearsal", jsonOnly(web.automationRehearsalHandler))
	mux.HandleFunc("POST /setup/automation/save", jsonOnly(web.automationChange(web.automationSave)))
	mux.HandleFunc("POST /setup/automation/delete/{kind}", jsonOnly(web.automationChange(web.automationDelete)))
	mux.HandleFunc("POST /setup/automation/templates/{id}", jsonOnly(web.automationChange(web.automationTemplateAdd)))
}
