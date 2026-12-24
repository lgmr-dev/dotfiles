#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../.."
ruby - <<'RUBY'
require 'yaml'
require 'json'
metadata = JSON.parse(File.read('.github/check-identities.json'))
abort 'unsupported required-check cutover schema' unless metadata['schema'] == 3 && metadata['stage'] == 'installer-required-pending-apply'
rendered = Hash.new { |names, workflow| names[workflow] = [] }
%w[test installer-engine].each do |name|
  jobs = YAML.load_file(".github/workflows/#{name}.yml", aliases: true).fetch('jobs')
  pool = jobs.keys.grep(/\Amac(-|\z)/)
  abort "#{name} gate does not wait for every job" unless jobs.fetch('gate').fetch('needs').sort == (jobs.keys - pool - ['gate']).sort
  abort "#{name} gate does not read the Mac suites" unless pool.empty? || jobs.fetch('gate').fetch('steps').last['run'] == 'python3 scripts/mac-pool.py gate'
  abort "#{name} gate can be skipped" unless jobs.fetch('gate')['if'] == 'always()'
  jobs.except(*pool).each do |id, job|
    matrix = job.dig('strategy', 'matrix')
    rows = [{}]
    if matrix
      dimensions = matrix.reject { |key, _| %w[include exclude].include?(key) }
      dimensions.each { |key, values| rows = rows.flat_map { |row| values.map { |value| row.merge(key => value) } } }
      rows = [] if dimensions.empty?
      rows += matrix.fetch('include', [])
      rows -= matrix.fetch('exclude', [])
    end
    rows.each do |row|
      rendered[name] << job.fetch('name', id).gsub(/\$\{\{ matrix\.(\w+) \}\}/) { row.fetch(Regexp.last_match(1)).to_s }
    end
  end
end
native_jobs = JSON.parse(File.read('.github/native-jobs.json'))
native = rendered['installer-engine']
abort "native jobs differ from emitted jobs: #{(native - native_jobs) + (native_jobs - native)}" unless native.sort == native_jobs.sort
emitted = rendered.values.flatten
abort 'duplicate emitted context' unless emitted.uniq == emitted
abort 'the required checks must be the gate of each workflow' unless metadata['required'] == ['quality gate', 'installer gate'] && (metadata['required'] - emitted).empty?
rules = JSON.parse(File.read('.github/rulesets/main-integrity.json')).fetch('rules')
checks = rules.find { |rule| rule['type'] == 'required_status_checks' }.fetch('parameters').fetch('required_status_checks')
abort 'ruleset contexts drifted' unless checks == metadata['required'].map { |name| {'context' => name, 'integration_id' => 15368} }
script = File.read('scripts/apply-repo-safeguards.sh')
contexts = script.match(/required_check_contexts\(\) \{\n    cat <<'EOF'\n(.*?)\nEOF/m)[1].lines.map(&:strip)
abort 'safeguard contexts drifted' unless contexts == metadata['required']
puts 'OK: emitted jobs, desired ruleset and frozen safeguard apply agree; live policy application remains explicit'
RUBY
ruby tests/static/assert_no_probot_branches.rb .github/settings.yml
