Pod::Spec.new do |s|
  s.name           = 'FieldLink'
  s.version        = '1.0.0'
  s.summary        = 'HTTPS and websockets to a field that proves itself with its own certificate'
  s.description    = s.summary
  s.license        = 'BSD-3-Clause'
  s.author         = 'Galaxia'
  s.homepage       = 'https://github.com/Galaxia5987/galaxia-fms'
  s.platforms      = { :ios => '16.4' }
  s.swift_version  = '5.9'
  s.source         = { git: '' }
  s.static_framework = true

  s.dependency 'ExpoModulesCore'

  s.source_files = "**/*.{h,m,swift}"
  s.pod_target_xcconfig = {
    'DEFINES_MODULE' => 'YES',
    'SWIFT_COMPILATION_MODE' => 'wholemodule'
  }
end
