# LinkedIn search partial rows

A 60-row paid run returned one posting without `companyName`. The old parser discarded the entire batch and its 59 readable jobs; the already-paid run then prevented another automatic attempt for 24 hours.

Valid native IDs whose employer/title/location/body is missing now use the existing `Unreadable` marker. They cannot create fabricated or body-less jobs, and remain visible in listing-quality statistics. Valid rows proceed through normal storage; an entirely unreadable batch or any native identity mismatch remains an error. Daily/24-hour reservations are unchanged.

Paid search now uses the existing board-health writer for both successful and failed fetches, so public health no longer keeps the last guest-search outcome while paid search follows a different path. The source log reports unreadable rows explicitly. The real 60-row dataset is reused for validation/replay without another paid start.
