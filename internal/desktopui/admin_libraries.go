package desktopui

import (
	"context"
	"fmt"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/fyom-org/fyom/internal/client"
)

type adminLibBundle struct {
	libs      []client.AdminLibrary
	providers []client.Provider
	settings  map[string]string
}

var scheduleOptions = []string{"0", "3600", "21600", "86400", "604800"}

func (a *App) scheduleName(v string) string {
	switch v {
	case "3600":
		return a.T("admin.scheduleHourly")
	case "21600":
		return a.T("admin.schedule6h")
	case "86400":
		return a.T("admin.scheduleDaily")
	case "604800":
		return a.T("admin.scheduleWeekly")
	}
	return a.T("admin.scheduleManual")
}

func (a *App) adminLibrariesPage() {
	refreshIx := ui.NewSignal(0)
	ctx := ui.Current()

	// Create/edit form state (page level, survives refreshes).
	fName := ui.NewSignal("")
	fType := ui.NewSignal("mixed")
	fProvider := ui.NewSignal("")
	fSource := ui.NewSignal("")
	fMeta := ui.NewSignal("nfo")
	editingID := ui.NewSignal("")
	formErr := ui.NewSignal("")
	jobText := ui.NewSignal("")

	confirmOpen := ui.NewSignal(false)
	confirmName := ui.NewSignal("")
	pickBusy := ui.NewSignal(false)
	var pendingLib *client.AdminLibrary

	bundle := ui.NewAsync(func() int { return refreshIx.Get() }, func(ctx context.Context, _ int) (*adminLibBundle, error) {
		libs, err := a.api.AdminLibraries(ctx)
		if err != nil {
			return nil, err
		}
		providers, err := a.api.AdminProviders(ctx)
		if err != nil {
			return nil, err
		}
		settings, err := a.api.AdminSettings(ctx)
		if err != nil {
			settings = map[string]string{}
		}
		return &adminLibBundle{libs: libs, providers: providers, settings: settings}, nil
	})

	var pollJob func(string)
	pollJob = func(jobID string) {
		a.mutate(func() error {
			job, err := a.api.GetJob(context.Background(), jobID)
			if err != nil {
				return err
			}
			a.pendingJob = job
			return nil
		}, func(err error) {
			if err != nil || a.pendingJob == nil {
				jobText.Set("")
				return
			}
			job := a.pendingJob
			if job.Terminal() {
				jobText.Set("")
				refreshIx.Set(refreshIx.Peek() + 1)
				return
			}
			jobText.Set(fmt.Sprintf("%s · %s %d/%d", a.T("admin.libraries.importing"), job.Stage, job.DoneItems, job.TotalItems))
			ctx.After(2*time.Second, func() { pollJob(jobID) })
		})
	}
	_ = pollJob

	submitForm := func() {
		name := fName.Peek()
		source := fSource.Peek()
		if name == "" {
			formErr.Set(a.T("admin.libraries.nameRequired"))
			return
		}
		if source == "" {
			formErr.Set(a.T("admin.libraries.sourceRequired"))
			return
		}
		providerID := fProvider.Peek()
		if providerID == "" {
			formErr.Set(a.T("admin.libraries.providerRequired"))
			return
		}
		formErr.Set("")
		if editingID.Peek() != "" {
			id := editingID.Peek()
			a.mutate(func() error {
				_, err := a.api.AdminUpdateLibrary(context.Background(), id, map[string]string{
					"name": name, "type": fType.Peek(), "provider_id": providerID,
					"source_path": source, "metadata_source": fMeta.Peek(),
				})
				return err
			}, func(err error) {
				if err != nil {
					formErr.Set(a.errText(err))
					return
				}
				editingID.Set("")
				fName.Set("")
				fSource.Set("")
				refreshIx.Set(refreshIx.Peek() + 1)
				a.toast(a.T("common.saved"))
			})
			return
		}
		a.mutate(func() error {
			_, err := a.api.AdminCreateLibrary(context.Background(), client.LibraryInput{
				Name: name, Type: fType.Peek(), ProviderID: providerID,
				SourcePath: source, MetadataSource: fMeta.Peek(),
			})
			return err
		}, func(err error) {
			if err != nil {
				formErr.Set(a.errText(err))
				return
			}
			fName.Set("")
			fSource.Set("")
			refreshIx.Set(refreshIx.Peek() + 1)
			a.toast(a.T("common.saved"))
		})
	}

	ui.ScrollView().Style(a.pagePad()).Children(func() {
		ui.Text(func() string { return a.T("admin.libraries") }).Style(titleStyle)
		ui.Errored(a.errorBox(), func() {
			ui.Loading(a.loadingBox(), func() {
				ui.Dynamic(func() {
					b := bundle.Get()
					if b == nil {
						return
					}
					if fProvider.Peek() == "" && len(b.providers) != 0 {
						fProvider.Set(b.providers[0].ID)
					}
					if a.lan {
						a.adminReadOnlyNotice()
						ui.Text(func() string { return a.T("admin.libraries.serverSide") }).Style(muted)
					}
					ui.Show(func() bool { return !a.lan }, func() {
						a.libraryForm(b, fName, fType, fProvider, fSource, fMeta, editingID, formErr, pickBusy, submitForm)
					})
					ui.Text(jobText).Style(smallMuted)
					if len(b.libs) == 0 {
						ui.Text(func() string { return a.T("admin.libraries.empty") }).Style(muted)
						return
					}
					for i := range b.libs {
						lib := b.libs[i]
						a.libraryRow(b, lib, jobText, pollJob, func(l *client.AdminLibrary) {
							pendingLib = l
							confirmName.Set(a.T("admin.confirmDeleteNamed", "name", l.Name))
							confirmOpen.Set(true)
						}, func() { refreshIx.Set(refreshIx.Peek() + 1) }, editingID, fName, fType, fProvider, fSource, fMeta)
					}
				})
			})
		})
	})
	ui.Dialog(confirmOpen, func(panel ui.Element) {
		panel.Style(s.Padding(20), s.Gap(14), s.MinWidth(340))
		ui.Text(confirmName).Style(s.FontSize(15))
		ui.Row().Style(s.Gap(10), s.Wrap(true), s.Justify(s.End)).Children(func() {
			ui.Button(func() string { return a.T("common.cancel") }).Label("Cancel delete").
				OnClick(func() { confirmOpen.Set(false) })
			ui.Button(func() string { return a.T("admin.delete") }).Label("Delete library").
				OnClick(func() {
					confirmOpen.Set(false)
					if pendingLib == nil {
						return
					}
					lib := pendingLib
					a.mutate(func() error {
						return a.api.AdminDeleteLibrary(context.Background(), lib.ID)
					}, func(err error) {
						if err != nil {
							a.toast(a.errText(err))
							return
						}
						refreshIx.Set(refreshIx.Peek() + 1)
					})
				})
			ui.PrimaryButton(func() string { return a.T("admin.libraries.deleteWithItems") }).Label("Delete library and items").
				OnClick(func() {
					confirmOpen.Set(false)
					if pendingLib == nil {
						return
					}
					lib := pendingLib
					a.mutate(func() error {
						return a.api.AdminDeleteLibraryItems(context.Background(), lib.ID)
					}, func(err error) {
						if err != nil {
							a.toast(a.errText(err))
							return
						}
						refreshIx.Set(refreshIx.Peek() + 1)
					})
				})
		})
	})
}

func (a *App) libraryForm(b *adminLibBundle, fName, fType, fProvider, fSource, fMeta, editingID, formErr *ui.Signal[string], pickBusy *ui.Signal[bool], submit func()) {
	providerIDs := make([]string, 0, len(b.providers))
	for _, p := range b.providers {
		providerIDs = append(providerIDs, p.ID)
	}
	ui.Column().Style(s.Gap(10), s.MaxWidth(640), s.Padding(16), s.Radius(10),
		s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
		ui.Text(func() string {
			if editingID.Get() != "" {
				return a.T("admin.edit")
			}
			return a.T("admin.libraries.new")
		}).Style(sectionStyle)
		ui.TextInput(fName).Placeholder(func() string { return a.T("admin.libraries.name") }).Label("Library name")
		ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Wrap(true)).Children(func() {
			ui.SelectNamed(fType, []string{"mixed", "movie", "show"}, func(v string) string {
				switch v {
				case "movie":
					return a.T("admin.libraries.typeMovie")
				case "show":
					return a.T("admin.libraries.typeShow")
				}
				return a.T("admin.libraries.typeMixed")
			}).Label("Library type")
			ui.SelectNamed(fProvider, providerIDs, func(v string) string { return v }).Label("Library provider")
			ui.SelectNamed(fMeta, []string{"nfo", "filename"}, func(v string) string {
				if v == "filename" {
					return a.T("admin.libraries.metadataFilename")
				}
				return a.T("admin.libraries.metadataNfo")
			}).Label("Metadata source")
		})
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.TextInput(fSource).Placeholder(func() string { return a.T("admin.libraries.sourcePath") }).
				Label("Source path").Style(s.Grow(1))
			ui.Button(func() string { return a.T("admin.libraries.browse") }).Label("Browse folder").
				Style(tapTarget()).Disabled(pickBusy.Get).
				OnClick(func() {
					if pickBusy.Peek() {
						return
					}
					pickBusy.Set(true)
					formErr.Set("")
					// The picker copies the chosen folder tree; on a phone
					// that can take a while, so it runs off the UI thread
					// and the form reports its progress.
					var paths []string
					a.mutate(func() error {
						var err error
						paths, err = mygo.Dialog.Open(mygo.OpenDialogOptions{Directory: true})
						return err
					}, func(err error) {
						pickBusy.Set(false)
						if err != nil {
							formErr.Set(err.Error())
							return
						}
						if len(paths) == 0 {
							return
						}
						p := paths[0]
						if mobilePlatform() {
							p = keepPickedPath(p)
						}
						fSource.Set(p)
					})
				})
		})
		if pickBusy.Get() {
			ui.Text(func() string { return a.T("admin.libraries.copying") }).Style(smallMuted)
		}
		if mobilePlatform() {
			ui.Text(func() string { return a.T("admin.libraries.pickHint") }).Style(smallMuted)
		}
		ui.Text(formErr).Style(errorStyle)
		ui.Row().Style(s.Gap(10)).Children(func() {
			ui.PrimaryButton(func() string {
				if editingID.Get() != "" {
					return a.T("admin.save")
				}
				return a.T("admin.create")
			}).Label("Submit library").Style(tapTarget()).Disabled(pickBusy.Get).OnClick(submit)
			if editingID.Get() != "" {
				ui.Button(func() string { return a.T("common.cancel") }).Label("Cancel edit").OnClick(func() {
					editingID.Set("")
					fName.Set("")
					fSource.Set("")
				})
			}
		})
	})
}

func (a *App) libraryRow(b *adminLibBundle, lib client.AdminLibrary, jobText *ui.Signal[string], pollJob func(string), askDelete func(*client.AdminLibrary), refresh func(), editingID, fName, fType, fProvider, fSource, fMeta *ui.Signal[string]) {
	schedule := ui.NewSignal(b.settings["library_refresh_interval_"+lib.ID])
	if schedule.Peek() == "" {
		schedule.Set("0")
	}
	lastSchedule := schedule.Peek()
	ui.Watch(schedule.Get, func(v, _ string) {
		if a.lan || v == lastSchedule {
			return
		}
		lastSchedule = v
		key := "library_refresh_interval_" + lib.ID
		a.mutate(func() error {
			return a.api.UpdateAdminSettings(context.Background(), map[string]string{key: v})
		}, func(err error) {
			if err != nil {
				a.toast(a.errText(err))
			}
		})
	})
	ui.Column().Style(statCard, s.Gap(8)).Children(func() {
		ui.Row().Style(s.Gap(12), s.Align(s.Center), s.Wrap(true)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(2), s.MinWidth(220)).Children(func() {
				ui.Text(lib.Name).Style(s.FontWeight(s.Bold), s.FontSize(16))
				ui.Text(fmt.Sprintf("%s · %s · %s", lib.Type, lib.ProviderID, lib.SourcePath)).Style(smallMuted)
				ui.Text(a.T("admin.libraries.itemsCount", "count", lib.ItemCount, "missing", lib.MissingCount)).Style(smallMuted)
			})
			ui.SelectNamed(schedule, scheduleOptions, a.scheduleName).Label("Schedule " + lib.Name).Disabled(a.lan)
			ui.Button(func() string { return a.T("admin.libraries.refresh") }).Label("Refresh " + lib.Name).Disabled(a.lan).OnClick(func() {
				if a.lan {
					return
				}
				a.mutate(func() error {
					resp, err := a.api.TriggerImport(context.Background(), lib.SourcePath, lib.ProviderID, lib.ID)
					if err != nil {
						return err
					}
					a.pendingJobID = resp.JobID
					return nil
				}, func(err error) {
					if err != nil {
						a.toast(a.errText(err))
						return
					}
					jobText.Set(a.T("admin.libraries.importing"))
					pollJob(a.pendingJobID)
				})
			})
			ui.Button(func() string { return a.T("admin.libraries.checkMissing") }).Label("Check missing " + lib.Name).Disabled(a.lan).OnClick(func() {
				if a.lan {
					return
				}
				a.mutate(func() error {
					n, err := a.api.AdminCheckMissing(context.Background(), lib.ID)
					if err == nil {
						a.pendingMissing = n
					}
					return err
				}, func(err error) {
					if err != nil {
						a.toast(a.errText(err))
						return
					}
					if a.pendingMissing != 0 {
						a.toast(a.T("admin.libraries.missingFound", "count", a.pendingMissing))
					} else {
						a.toast(a.T("admin.libraries.allAvailable"))
					}
					refresh()
				})
			})
			if !a.lan {
				ui.Button(func() string { return a.T("admin.edit") }).Label("Edit " + lib.Name).OnClick(func() {
					editingID.Set(lib.ID)
					fName.Set(lib.Name)
					fType.Set(lib.Type)
					fProvider.Set(lib.ProviderID)
					fSource.Set(lib.SourcePath)
					fMeta.Set(lib.MetadataSource)
				})
				ui.Button(func() string { return a.T("admin.delete") }).Label("Delete " + lib.Name).OnClick(func() {
					l := lib
					askDelete(&l)
				})
			}
		})
	})
}
