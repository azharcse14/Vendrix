# deploy.yml er niyom er check (13.6, CI te chole): ruby .github/deploy-test.rb
require "yaml"
require "tmpdir"

dir = __dir__
jobs = YAML.safe_load(File.read("#{dir}/workflows/deploy.yml"), aliases: true).fetch("jobs")
bad = []
check = ->(ok, msg) { bad << msg unless ok }

# SSH key wala job e third-party code na: shudhu artifact namano ar run
secret_jobs = jobs.select { |_, j| j.key?("environment") || j.to_s.include?("secrets.") }
check.(secret_jobs.keys.sort == %w[production staging], "secret/environment job shudhu staging, production: #{secret_jobs.keys}")
secret_jobs.each do |name, j|
  j["steps"].each do |s|
    check.(!s["uses"] || s["uses"].start_with?("actions/download-artifact@"), "#{name}: secret job e action: #{s["uses"]}")
    check.(s["run"].to_s !~ /(^|[\s;&|(])(dart|flutter|go|npm|pip|make|bash)\s/, "#{name}: secret job e build/script: #{s["name"]}")
  end
end
build = jobs.fetch("build", {})
check.(!build.empty? && !build.key?("environment") && !build.to_s.include?("secrets."), "build job chai, environment ar secret chhara")
check.(jobs.dig("staging", "needs") == "build", "staging needs build")
check.(jobs.dig("production", "needs") == "staging", "production needs staging")

# guard
trusted = ["vars.DEPLOY_ENABLED == 'true'", "github.event.workflow_run.conclusion == 'success'",
           "github.event.workflow_run.event == 'push'", "github.event.workflow_run.head_branch == 'main'",
           "github.event.workflow_run.head_repository.full_name == github.repository"]
%w[build staging].each do |n|
  check.(jobs.dig(n, "if").to_s.split(" && ").map(&:strip) == trusted, "#{n}: if e shob guard (shudhu &&)")
end
check.(jobs.dig("production", "if") == "vars.DEPLOY_ENABLED == 'true' && vars.DEPLOY_PRODUCTION_ENABLED == 'true'", "production er guard")
check.(jobs.dig("deployed", "if") == "vars.DEPLOY_ENABLED == 'true'" && jobs.dig("deployed", "needs") == "production", "deployed er guard")

jobs.each do |n, j|
  j["steps"].each { |s| check.(!s["uses"] || s["uses"] =~ /@\h{40}\z/, "#{n}: SHA pin nai: #{s["uses"]}") }
end
Dir["#{dir}/workflows/*.yml"].each do |f|
  check.(!File.read(f).include?("pub global activate"), "#{File.basename(f)}: lock chhara `pub global activate`")
end

# purono commit deploy na: SSH key er step er age main er tip milano (run block ta nakol `gh` diye chalai)
secret_jobs.each do |name, j|
  steps = j["steps"]
  i = steps.index { |s| s["run"].to_s.include?("commits/main") }
  ssh = steps.index { |s| s.to_s.include?("secrets.") }
  next check.(false, "#{name}: deploy er age main er tip milano step nai") unless i && ssh && i < ssh && !steps[i]["if"]

  Dir.mktmpdir do |d|
    File.write("#{d}/gh", "#!/bin/sh\n[ -n \"$TIP\" ] || exit 1\necho \"$TIP\"\n", perm: 0o755)
    run = lambda do |tip|
      env = { "PATH" => "#{d}:#{ENV["PATH"]}", "TIP" => tip, "SHA" => "a" * 40, "GITHUB_REPOSITORY" => "o/r" }
      system(env, "bash", "--noprofile", "--norc", "-eo", "pipefail", "-c", steps[i]["run"], %i[out err] => File::NULL)
    end
    check.(run.("a" * 40), "#{name}: sha main er tip hole pass")
    check.(!run.("b" * 40), "#{name}: purono sha te fail")
    check.(!run.(""), "#{name}: gh fail hole fail")
  end
end

abort bad.map { |m| "FAIL #{m}" }.join("\n") unless bad.empty?
puts "deploy test: ok"
