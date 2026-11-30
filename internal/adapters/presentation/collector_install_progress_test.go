package presentation

import "testing"

func TestCollectorInstallProgressTracksUploadAndRealServiceMilestones(t *testing.T) {
	job := &collectorInstallJob{}
	if !job.begin() {
		t.Fatal("could not start install")
	}
	job.step("package")
	job.advance("package", 46)
	writer := &collectorProgressWriter{job: job}
	writer.Write([]byte("STEP system\nPROGRESS system 99\n"))
	if got := job.progress; got.Step != "package" || got.Percent != 46 {
		t.Fatalf("upload status regressed: %+v", got)
	}
	writer.Write([]byte("STEP service\nPROGRESS service 4"))
	writer.Write([]byte("0\nPROGRESS service 20\nPROGRESS package 99\n"))
	if got := job.progress; got.Step != "service" || got.Percent != 40 {
		t.Fatalf("service status did not follow the completed milestones: %+v", got)
	}
	job.finish(Result{}, "OK", false)
	if got := job.progress; got.Running || got.Percent != 100 {
		t.Fatalf("finished install status: %+v", got)
	}
}
