# NetSim Phase 1 - Primary source findings (simulation kernel, heap, RNG, testing, fuzzing)

- Date of reading: 2026-12-14.
- Local Go toolchain used for version-pinned source reading: go1.25.1 windows/amd64 (confirmed with `go version`; `C:\Program Files\Go\VERSION` contains `go1.25.1`, `time 2025-08-27T15:49:40Z`).

Conventions used below:

- Every quotation is copied from text read in this session. Line breaks inside a quoted passage are joined with single spaces; wording, punctuation and typographic quotes are unchanged.
- Go doc comments are quoted without their leading `// `; `[Bracketed]` names are the doc links exactly as written in the source.
- Pages marked **[raw]** were fetched as raw page text. Pages marked **[extracted]** were fetched with a tool that returns model-extracted text; every quotation taken from those pages was re-checked with a second, independent request asking whether the exact string occurs on the page (all answered YES) unless the fact is explicitly marked "not presence-verified".
- "not stated in the pages read" means the question was checked against everything listed in that section's Read status and no text answering it was found. Nothing has been filled in from memory.

## Independent verification (second pass)

After this file was written, the design-relevant quotations were checked again, independently of
the tool that produced them. Each web page was downloaded once more and searched for the exact
quoted text after removing HTML markup and collapsing whitespace. Each Go source quotation was
searched in the local go1.25.1 source after stripping comment prefixes and doc-link brackets. Every
quotation that is used in [../specs/phase-01.md](../specs/phase-01.md) matched. Notes:

- The ns-3 page prints the emphasis markers of the `ScheduleNow` sentence literally (`_after_`,
  `_before_`). Quotations keep them.
- In `heap.go`, `Push`, `Pop`, `heap.Push` and `heap.Pop` are doc links written in brackets. The
  specification quotes that sentence with the brackets removed.
- One quotation in section 5 could not be matched by exact search because of its list formatting
  ("The following types are allowed: ..."). The supported argument types are confirmed instead by
  the fuzzing guide (section 6), which lists them.

---

## 1. ns-3 Manual, release 3.45, "Events and Simulator"

**Read status.** Fetched **[raw]** and read fully: https://www2.nsnam.org/docs/release/3.45/manual/html/events.html (page title "2.1. Events and Simulator"). Sections read: chapter introduction, 2.1.1 Event, 2.1.2 Simulator (including "Common scheduling operations", "Maintaining the simulation context", 2.1.2.1 Available Simulator Engines), 2.1.3 Time, 2.1.4 Scheduler. No local files.

- **What a discrete-event simulator does; time jumps between events.**
  > "Conceptually, the simulator keeps track of a number of events that are scheduled to execute at a specified simulation time. The job of the simulator is to execute the events in sequential time order."
  > "If, for example, an event scheduled for simulation time “100 seconds” is executed, and the next event is not scheduled until “200 seconds”, the simulator will immediately jump from 100 seconds to 200 seconds (of simulation time) to execute the next event."
  Ref: events.html, chapter introduction (before 2.1.1).

- **Exit when the queue is empty.**
  > "Once the completion of an event occurs, the simulator will move to the next event (or will exit if there are no more events in the event queue)."
  Ref: events.html, chapter introduction.

- **The four things the simulator needs** (introduced by "To make this all happen, the simulator needs a few things:").
  > "1. a simulator object that can access an event queue where events are stored and that can manage the execution of events"
  > "2. a scheduler responsible for inserting and removing events from the queue"
  > "3. a way to represent simulation time"
  > "4. the events themselves"
  Ref: events.html, chapter introduction (numbered list).

- **Definition of an event.**
  > "An event represents something that changes the simulation status, i.e., between two events the simulation status does not change, and the event will likely change it (it could also not change anything)."
  > "An example of an event is the reception of a packet, or the expiration of a timer."
  Ref: events.html, "2.1.1. Event".

- **Event as a delayed function call.**
  > "Note that another way to understand an event is to consider it as a delayed function call."
  > "With the due differences, a discrete event simulation is not much different from a “normal” program where the functions are not called immediately, but are marked with a “time”, and the time is used to decide the order of the functions execution."
  Ref: events.html, "2.1.1. Event".

- **Simulated time only goes forward.**
  > "Depending on the simulation complexity the simulated time can advance faster or slower then the “real” time, but like a “real” time can only go forward."
  Ref: events.html, "2.1.1. Event" (the word "then" is as printed).

- **What makes up an event** (list introduced by "An event is represented by:").
  > "- The time at which the event will happen"
  > "- A pointer to the function that will “handle” the event,"
  > "- The parameters of the function that will handle the event (if any),"
  > "- Other internal structures."
  Ref: events.html, "2.1.1. Event".

- **What scheduling returns and what the client can do with it.**
  > "An event is scheduled through a call to `Simulator::Schedule`, and once scheduled, it can be canceled or removed."
  > "When an event is scheduled by the Simulator, an `EventId` is returned. The client may use this event ID to later cancel or remove the event; see the example program `src/core/examples/sample-simulator.{cc,py}` for example usage."
  Ref: events.html, "2.1.1. Event".

- **Cancel versus remove.**
  > "Removal implies removal from the scheduler data structure, while cancel keeps them in the data structure but sets a boolean flag that suppresses calling the bound event function at the scheduled time."
  Ref: events.html, "2.1.1. Event".

- **Relative cost and memory of cancel versus remove.**
  > "Cancelling an event is typically less computationally expensive than removing it, but cancelled events consumes more memory in the scheduler data structure, which might impact its performances."
  Ref: events.html, "2.1.1. Event".

- **Order of simultaneous events (unique ID, FIFO).**
  > "Events are handled in increasing order of simulator time, and in the case of two events with the same scheduled time, the event with the lowest unique ID (a monotonically increasing counter) will be handled first."
  > "In other words tied events are handled in FIFO order."
  Ref: events.html, "2.1.1. Event".

- **Ties are common and must be considered.**
  > "While developing a model this must be carefully taken into account."
  Context: the preceding sentences say concurrent events are "common for a number of reasons, one of them being the time representation".
  Ref: events.html, "2.1.1. Event".

- **Simulation time during event execution.**
  > "During the event execution, the simulation time will not advance, i.e., each event is executed in zero time."
  > "When this assumption does not hold, it is necessary to schedule a second event to mimic the end of the computationally intensive task."
  Ref: events.html, "2.1.1. Event".

- **The three common scheduling operations** (introduced by "It provides three variants to do so (ordered from most commonly used to least commonly used):").
  > "- Schedule methods which allow you to schedule an event in the future by providing the delay between the current simulation time and the expiration date of the target event."
  > "- ScheduleNow methods which allow you to schedule an event for the current simulation time: they will execute _after_ the current event is finished executing but _before_ the simulation time is changed for the next event."
  > "- ScheduleDestroy methods which allow you to hook in the shutdown process of the Simulator to cleanup simulation resources: every ‘destroy’ event is executed when the user calls the Simulator::Destroy method."
  Ref: events.html, "2.1.2. Simulator", item "2. Common scheduling operations".

- **Simulator::Run and what stops the main loop.**
  > "Once the main loop starts running, it will sequentially execute all scheduled events in order from oldest to most recent until there are either no more events left in the event queue or Simulator::Stop has been called."
  Ref: events.html, "2.1.2. Simulator".

- **Relative scheduling example** (`Simulator::Schedule(Seconds(10), &handler, 10, 5);`).
  Ref: events.html, "2.1.2. Simulator", item "1. Handling event handlers with different signatures". Limit stated there: "the _ns-3_ Schedule methods recognize automatically functions and methods only if they take less than 5 arguments."

- **Context is inherited by Schedule and ScheduleNow.**
  > "To associate a context to each event, the Schedule, and ScheduleNow methods automatically reuse the context of the currently-executing event as the context of the event scheduled for execution later."
  Ref: events.html, "2.1.2. Simulator", item "3. Maintaining the simulation context".

- **Pre-event hook (relevant to tracing).**
  > "One can use this to perform any housekeeping actions before the next event actually executes."
  Ref: events.html, "2.1.2.1. Available Simulator Engines"; the hook is declared on the page as `SimulatorImpl::PreEventHook( const EventId & id)`.

- **Internal time representation.**
  > "_ns-3_ internally represents simulation times and durations as 64-bit signed integers (with the sign bit used for negative durations)."
  > "The time values are interpreted with respect to a “resolution” unit in the customary SI units: fs, ps, ns, us, ms, s, min, h, d, y."
  > "The unit defines the minimum Time value. It can be changed once before any calls to Simulator::Run(). It is not stored with the 64-bit time value itself."
  Ref: events.html, "2.1.3. Time".

- **Resolution table, nanosecond row.**
  > "| Nanoseconds | 1 ns | ~292 years |"
  Other rows as printed: Seconds "1 s" / "~2.9 × 10¹¹ years"; Milliseconds "1 ms" / "~2.9 × 10⁸ years"; Microseconds "1 µs" / "~2.9 × 10⁵ years"; Picoseconds "1 ps" / "~107 days"; Femtoseconds "1 fs" / "~2.6 hours".
  Ref: events.html, "2.1.3. Time".

- **Precision versus span trade-off; sub-resolution rounding.**
  > "When calling `Time::SetResolution()`, there is a trade-off between the precision of time measurements and the maximum simulation time span that can be represented."
  > "For example, if the resolution is set to nanoseconds, values like `Seconds(1e-10)` will be rounded to zero."
  Ref: events.html, "2.1.3. Time", Note boxes.

- **Job of the Scheduler; default scheduler.**
  > "The main job of the Scheduler classes is to maintain the priority queue of future events."
  > "The default scheduler is MapScheduler which uses a std::map<> to store events in time order."
  Ref: events.html, "2.1.4. Scheduler". The same section states: "The scheduler can be changed at any time via Simulator::SetScheduler()."

- **No single best priority queue.**
  > "Because event distributions vary by model there is no one best strategy for the priority queue, so _ns-3_ has several options with differing tradeoffs."
  > "For modest execution times (less than an hour, say) the choice of priority queue is usually not significant; configuring the build type to optimized is much more important in reducing execution times."
  Ref: events.html, "2.1.4. Scheduler".

- **Complexity table rows requested** (quoted exactly as the page rendered them; "Logarithms" and "st::map" are as printed). The column layout is garbled in the fetched rendering: the header reads "SchedulerImpl Type | Method | Time | | Space" and the next row "Insert() | RemoveNext() | Overhead | Per Event".
  > "| HeapScheduler | Heap on std::vector | Logarithmic | Logarithmic | 24 bytes | 0 |"
  > "| PriorityQueueScheduler | std::priority_queue<,std::vector> | Logarithmic | Logarithms | 24 bytes | 0 |"
  > "| MapScheduler | st::map | Logarithmic | Constant | 40 bytes | 32 bytes |"
  Ref: events.html, "2.1.4. Scheduler", complexity table. The accompanying text says the table summarises "their time and space complexity on Insert() and RemoveNext()".

- **DefaultSimulatorImpl.**
  > "DefaultSimulatorImpl This is a classic sequential discrete event simulator engine which uses a single thread of execution. This engine executes events as fast as possible."
  Ref: events.html, "2.1.2.1. Available Simulator Engines".

- **RealtimeSimulatorImpl.**
  > "RealtimeSimulatorImpl This adapter attempts to execute in real time by pacing the wall clock evolution. This pacing is “best effort”, meaning actual event execution may not occur exactly in sync, but close to it."
  Ref: events.html, "2.1.2.1. Available Simulator Engines". The same bullet says it "is normally only used with the DefaultSimulatorImpl".

- **One core engine, several adapters.**
  > "The distinction between a core engine and an adapter is the following: there can only ever be one core engine running, while there can be several adapters chained up each providing a variation on the base engine execution."
  Ref: events.html, "2.1.2.1. Available Simulator Engines".

- **When the engine type may be set.**
  > "The simulator engine type can be set once, but must be set before the first call to the Simulator() API."
  > "The engine type can be changed after Simulator::Destroy() but before any additional calls to the Simulator API, for instance when executing multiple runs in a single _ns-3_ invocation."
  Ref: events.html, "2.1.2.1. Available Simulator Engines".

- **not stated in the pages read:** the page does not give an explicit API for absolute-time scheduling (the text describes delays relative to the current simulation time), does not describe an execution-count limit, and does not describe random seeding.

---

## 2. OMNeT++ Simulation Manual (doc.omnetpp.org)

**Read status.** Start URL https://doc.omnetpp.org/manual/index fetched **[raw]** and read fully; the Table of Contents hrefs were extracted from that page. Manual pages carry the footer "© Copyright 1992-2024, András Varga and OpenSim Ltd."; the index reports "Created from commit 7baaacbe06", the Simple Modules and Messages pages "Created from commit a2a6c68a91". Pages read:

- https://doc.omnetpp.org/manual/index - fully (table of contents only).
- https://doc.omnetpp.org/manual/ch-overview - **[raw]**, fully (sections 2.1-2.3; only the self-message/timer sentence is relevant).
- https://doc.omnetpp.org/manual/ch-simple-modules - **[raw]**, fully (sections 4.1-4.15 and footnotes). The first request returned a transport error; the second succeeded.
- https://doc.omnetpp.org/manual/ch-messages - **[raw]**, fully (sections 5.1-5.5).
- https://doc.omnetpp.org/manual/ch-config-sim - **[extracted]**, partially: sections 10.1.1, 10.2.1, 10.4.6, 10.4.7 and 10.5.x were targeted; the rest of the chapter was not read.
- https://doc.omnetpp.org/manual/appendix-config-options - **[extracted]**, partially: entries `simtime-scale`, `simtime-resolution`, `sim-time-limit`, `cpu-time-limit`, `seed-set`, `num-rngs`, `rng-class` were targeted.
- https://doc.omnetpp.org/manual/ch-run-sim - **[extracted]**, partially: section 11.10 "Stopping Condition" and seed-related sentences.
- https://doc.omnetpp.org/manual/ch-sim-lib - **[extracted]**, partially: section 7.3 "Random Number Generators" sentences.
- https://doc.omnetpp.org/manual/ch-parallel-exec - **[extracted]**, partially: searched only for statements about sequential execution and determinism.
- API reference: https://doc.omnetpp.org/api/api-index and https://doc.omnetpp.org/api/api-list (used only to resolve class page URLs), then https://doc.omnetpp.org/api/classomnetpp_1_1cEvent.html, https://doc.omnetpp.org/api/classomnetpp_1_1cSimpleModule.html, https://doc.omnetpp.org/api/classomnetpp_1_1cFutureEventSet.html and https://doc.omnetpp.org/api/classomnetpp_1_1cMessage.html - **[extracted]**, partially (the methods named below).

### 2.1 Model of computation and the FES

- **Definition of a discrete event system.**
  > "A _discrete event system_ is a system where state changes (events) happen at discrete instances in time, and events take zero time to happen."
  Ref: ch-simple-modules, "4.1.1. Discrete Event Simulation".

- **Terminology.**
  > "The time when events occur is often called _event timestamp_; with OMNeT++ we use the term _arrival time_"
  > "Time within the model is often called _simulation time_, _model time_, or _virtual time_, as opposed to real time or CPU time"
  Ref: ch-simple-modules, "4.1.1. Discrete Event Simulation".

- **FES definition and the event loop.**
  > "Discrete event simulation maintains the set of future events in a data structure often called FES (Future Event Set) or FEL (Future Event List)."
  > "Events are processed in strict timestamp order to maintain causality, that is, to ensure that no current event may have an effect on earlier events."
  Ref: ch-simple-modules, "4.1.2. The Event Loop". The pseudocode on that page is: `while (FES not empty and simulation not yet complete) { retrieve first event from FES; t:= timestamp of this event; process event; (processing may insert new events in FES or delete existing ones) }`.

- **Operations the FES supports.**
  > "The user code may also remove events from the FES, for example, when canceling timeouts."
  Ref: ch-simple-modules, "4.1.2. The Event Loop" (insert and delete; "retrieve first event" is in the pseudocode). The API page for cFutureEventSet lists `insert`, `peekFirst`, `removeFirst`, `putBackFirst`, `remove`, `isEmpty`, `clear`, `getLength`, `get`, `sort` (see 2.6 below).

- **What stops the loop.**
  > "The simulation stops when there are no events left (this rarely happens in practice) or when it isn’t necessary for the simulation to run further because the model time or the CPU time has reached a given limit, or because the statistics have reached the desired accuracy."
  Ref: ch-simple-modules, "4.1.2. The Event Loop".

- **FES implementation.**
  > "The implementation of the FES is a crucial factor in the performance of a discrete event simulator. In OMNeT++, the FES is replaceable, and the default FES implementation uses _binary heap_ as the data structure."
  > "Binary heap is generally considered to be the best FES algorithm for discrete event simulation as it provides a good, balanced performance for most workloads. (Exotic data structures like _skiplist_ may perform better than heap in some cases.)"
  Ref: ch-simple-modules, "4.1.5. FES Implementation".

- **Events are messages.**
  > "OMNeT++ uses messages to represent events."
  > "Events like “timeout expired” are implemented by the module sending a message to itself."
  Ref: ch-simple-modules, "4.1.3. Events and Event Execution Order in OMNeT++".

- **Messages are inserted into the FES by the recipient's arrived() method, not hop by hop.**
  > "Message sending is implemented like this: the arrival time and the bit error flag of a message are calculated right inside the send() call, then the message is inserted into the FES with the calculated arrival time. The message does _not_ get scheduled individually for each link. This implementation was chosen because of its run-time efficiency."
  Ref: ch-simple-modules, "4.7.6. Packet Transmissions", "Implementation of Message Sending".

### 2.2 Ordering of simultaneous events and message priority

- **Ordering rules (three levels).**
  > "1. The message with the __earlier arrival time__ is executed first. If arrival times are equal,"
  > "2. the one with the __higher scheduling priority__ (smaller numeric value) is executed first. If priorities are the same,"
  > "3. the one __scheduled/sent earlier__ is executed first."
  Ref: ch-simple-modules, "4.1.3. Events and Event Execution Order in OMNeT++". The page adds: "_Scheduling priority_ is a user-assigned integer attribute of messages."

- **Priority field and its use in practice.**
  > "The _scheduling priority_ field is used by the simulation kernel to determine the delivery order of messages that have the same arrival time values. This field is rarely used in practice."
  Ref: ch-messages, "5.1. Overview". The setter is listed in ch-messages "5.2.1. Basic Usage" as `void setSchedulingPriority(short p);` and the getter as `short getSchedulingPriority() const;`.

- **API description of the priority and its constraint.**
  > "Sets the scheduling priority of this event."
  > "The scheduling priority must not be modified while the event is scheduled, i.e. is owned by the FES."
  Ref: https://doc.omnetpp.org/api/classomnetpp_1_1cEvent.html, method `setSchedulingPriority(short p)`. The middle sentence begins "Scheduling priority is used when the simulator inserts messages into the future events set (FES)"; its remainder was returned only as a paraphrase and is not quoted.

- **API ordering rule.**
  > "If several events have identical timestamp values (arrival times), further fields decide their ordering: first, scheduling priority and then, insertion order."
  Ref: https://doc.omnetpp.org/api/classomnetpp_1_1cEvent.html, class description. The `shouldPrecede` method is described as "Returns true if this event precedes the given one in scheduling order, and false otherwise."; the criteria are listed as arrival time first, scheduling priority second, "the scheduling order (a.k.a FES insertion order) third" (reported by the extraction tool as separate fragments).

- **Default priority value: not stated in the pages read.** Neither the manual nor the four API pages read give a default value. The cMessage API page shows only the constructors `cMessage(const cMessage &msg)` and `cMessage(const char *name = nullptr, short kind = 0)` (marked explicit); the manual shows `cMessage(const char *name=nullptr, short kind=0);`.

- **Zero priority: not stated in the pages read.** The only rule given is "(smaller numeric value) is executed first" (4.1.3); zero is not singled out anywhere.

- **Caveat about using priority: not stated in the pages read** beyond "This field is rarely used in practice." (ch-messages 5.1) and the "must not be modified while the event is scheduled" constraint above.

### 2.3 Simulation time

- **Representation.**
  > "`SimTime` class stores simulation time in a 64-bit integer, using decimal fixed-point representation."
  > "The resolution is controlled by the _scale exponent_ global configuration variable; that is, `SimTime` instances have the same resolution. The exponent can be chosen between -18 (attosecond resolution) and 0 (seconds)."
  Ref: ch-simple-modules, "4.1.4. Simulation Time" (which also states `simtime_t` "is by default a typedef to the `SimTime` class").

- **Range table (values as printed; the fetched rendering duplicated the math markup).**
  > "| -12 | 10^-12 s (1 ps) | ±106.75 days |"
  > "| -9 | 10^-9 s (1 ns) | ±292.27 years |"
  > "| 0 | 1s | ±2.9227e11 years |"
  Other rows: -18 (1 as) ±9.22 s; -15 (1 fs) ±153.72 minutes; -6 (1 us) ±292271 years; -3 (1 ms) ±2.9227e8 years.
  Ref: ch-simple-modules, "4.1.4. Simulation Time".

- **Negative values exist for arithmetic; maximum time accessor.**
  > "Note that although simulation time cannot be negative, it is still useful to be able to represent negative numbers because they often arise during the evaluation of arithmetic expressions."
  The page lists `getMaxTime(), which returns the maximum simulation time that can be represented at the current scale exponent` and the macros `SIMTIME_ZERO` and `SIMTIME_MAX`.
  Ref: ch-simple-modules, "4.1.4. Simulation Time".

- **Default scale and the configuration option.**
  > "Sets the scale exponent, and thus the resolution of time for the 64-bit fixed-point simulation time representation."
  > "Accepted values are -18..0; for example, -6 selects microsecond resolution."
  > "-12 means picosecond resolution, with a maximum simtime of ~110 days."
  > "DEPRECATED in favor of simtime-resolution."
  The entry is shown as `simtime-scale = <int>, default: -12` (global setting). The `simtime-resolution` entry has default `ps` and says "The default is picosecond resolution, which offers a range of ~110 days."
  Ref: https://doc.omnetpp.org/manual/appendix-config-options, entries `simtime-scale` and `simtime-resolution`.

- **Maximum representable simulation time with the default scale:** "~110 days" (appendix-config-options, quoted above) and "±106.75 days" (the -12 row of the table in 4.1.4, quoted above).

- **Why floating-point time is problematic.**
  > "Converting a `SimTime` to `double` may lose precision because `double` only has a 52-bit mantissa. Earlier versions of OMNeT++ used `double` for the simulation time, but that caused problems in long simulations that relied on fine-grained timing, for example, MAC protocols."
  > "Other problems were the accumulation of rounding errors, and non-associativity (often (x+y)+z≠x+(y+z), see (Goldberg 1991)) which meant that two `double` simulation times could not be reliably compared for equality."
  Ref: ch-simple-modules, "4.1.4. Simulation Time", Note box. The same section states: "There is no implicit conversion from `SimTime` to `double`, mostly because it would conflict with overloaded arithmetic operations of `SimTime`".

### 2.4 Execution model (single thread, handleMessage, coroutines)

- **handleMessage.**
  > "handleMessage(cMessage *msg). It is invoked with the message as a parameter whenever the module receives a message. handleMessage() is expected to _process_ the message and then return. Simulation time never elapses inside handleMessage() calls, only between them."
  Ref: ch-simple-modules, "4.2. Components, Simple Modules, Channels".

- **activity().**
  > "activity() is started as a coroutine [2] at the beginning of the simulation, and it runs until the end of the simulation (or until the function returns or otherwise terminates). Messages are obtained with receive() calls. Simulation time elapses inside receive() calls."
  Footnote [2]: "Cooperatively scheduled thread, explained later."
  Ref: ch-simple-modules, "4.2. Components, Simple Modules, Channels".

- **Coroutines are cooperative, not preemptive.**
  > "Coroutines are similar to threads, but are scheduled non-preemptively (this is also called cooperative multitasking)."
  > "Thus, the receive() and wait() calls are special points in the activity() function because they are where - simulation time elapses in the module, and - other modules get a chance to execute."
  Ref: ch-simple-modules, "4.4.2. activity()", subsection "activity() Is Run as a Coroutine".

- **The simulation program is single-threaded.**
  > "It is safe to use a static variable here because the simulation program is single-threaded."
  Ref: ch-simple-modules, footnote [19] (attached to section 4.15.6 "Emitting Signals").

- **handleMessage preferred.**
  > "Generally, handleMessage() should be preferred to activity(), due to scalability and other practical reasons."
  Ref: ch-simple-modules, "4.2. Components, Simple Modules, Channels".

- **Event-loop pseudocode with both styles.**
  `while (FES not empty and simulation not yet complete) { retrieve first event from FES; t:= timestamp of this event; m:= module containing this event; if (m works with handleMessage()) m->handleMessage( event ) else transferTo( m ) }`
  Ref: ch-simple-modules, "4.4.1. handleMessage()", subsection "Function Called for Each Event".

- **Events "one at a time": not stated in the pages read.** No sentence with that wording was found in ch-simple-modules, ch-messages, ch-overview, ch-sim-lib or ch-parallel-exec. The closest statements are "Events are processed in strict timestamp order to maintain causality" (4.1.2) and "Events are removed from the FES one by one, and processed by invoking their execute() methods." (https://doc.omnetpp.org/api/classomnetpp_1_1cEvent.html, class description).

- **A reason given for preferring handleMessage (cost of coroutines).**
  > "Coroutines are at the heart of OMNeT++, and the simulation programmer doesn’t ever need to call transferTo() or other functions in the coroutine library, nor does the programmer need to care about the coroutine library implementation."
  Ref: ch-simple-modules, "4.4.2. activity()". The same section lists "run-time overhead: switching between coroutines is slower than a simple function call" and "limited scalability: coroutine stacks can unacceptably increase the memory requirements".

### 2.5 Scheduling API (scheduleAt, scheduleAfter, cancelEvent, timers)

- **Self-messages implement timers.**
  > "Nearly all simulation models need to schedule future events in order to implement timers, timeouts, delays, etc."
  > "In OMNeT++, you can solve such tasks by having the simple module send a message to itself; the message will be delivered to the simple module at a later point in time. Messages used this way are called _self-messages_, and the module class has special methods for them that allow for implementing self-messages without gates and connections."
  Ref: ch-simple-modules, "4.7.1. Self-Messages". Also ch-overview, "2.1.3. Messages, Gates, Links": "The “local simulation time” of a module advances when the module receives a message. The message can arrive from another module or from the same module (_self-messages_ are used to implement _timers_)."

- **scheduleAt takes an absolute time.**
  > "The module can send a message to itself using the scheduleAt() function. scheduleAt() accepts an _absolute_ simulation time:"
  Code shown: `scheduleAt(t, msg);`
  Ref: ch-simple-modules, "4.7.1. Self-Messages", "Scheduling an Event".

- **scheduleAfter takes a delta and is equivalent.**
  > "Since the target time is often relative to the current simulation time, the function has another variant, scheduleAfter(), which takes a _delta_ instead of an absolute simulation time. The following calls are equivalent:"
  Code shown: `scheduleAt(simTime()+delta, msg);` and `scheduleAfter(delta, msg);`
  Ref: ch-simple-modules, "4.7.1. Self-Messages", "Scheduling an Event". API wording (cSimpleModule, `scheduleAfter`): "equivalent to scheduleAt(simTime()+delay, msg)".

- **API description of scheduleAt; double-scheduling.**
  > "Schedules a self-message."
  > "It will be delivered back to the module via receive() or handleMessage() at simulation time t."
  > "If it is scheduled, you cannot schedule it again without calling cancelEvent() first."
  Ref: https://doc.omnetpp.org/api/classomnetpp_1_1cSimpleModule.html, method `scheduleAt(simtime_t t, cMessage *msg)`.

- **cancelEvent semantics and return when the message is not scheduled.**
  > "The cancelEvent() function takes a pointer to the message to be canceled, and also returns the same pointer. After canceling it, you may delete the message or reuse it in subsequent scheduleAt() calls. cancelEvent() has no effect if the message is not scheduled at that time."
  Ref: ch-simple-modules, "4.7.1. Self-Messages", "Canceling an Event". API wording (cSimpleModule, `cancelEvent`): "If the message is not currently scheduled, nothing happens." The API page states nothing about the return value.

- **cancelAndDelete.**
  > "There is also a convenience method called cancelAndDelete(), implemented as `if (msg!=nullptr) delete cancelEvent(msg)`. This method is primarily useful for writing destructors."
  Ref: ch-simple-modules, "4.7.1. Self-Messages", "Canceling an Event".

- **Re-scheduling a timer.**
  > "To reschedule an event that is currently scheduled to a different simulation time, it must first be canceled using cancelEvent()."
  Code shown: `if (msg->isScheduled()) cancelEvent(msg); scheduleAt(simTime() + delay, msg);`
  > "Using these dedicated functions is potentially more efficient than the cancelEvent() + scheduleAt() combination."
  Ref: ch-simple-modules, "4.7.1. Self-Messages", "Re-scheduling an Event" (the "dedicated functions" are `rescheduleAt(t, msg);` and `rescheduleAfter(delta, msg);`).

- **isScheduled.**
  > "You can determine whether a message is currently in the FES by calling its isScheduled() member function."
  Ref: ch-simple-modules, "4.7.1. Self-Messages". API wording (cEvent): "Returns true if this event is in the future events set (FES)."

- **Scheduled messages belong to the kernel.**
  > "The same applies to messages that have been scheduled; they belong to the simulation kernel until they are delivered back to the module."
  > "To enforce these rules, all message sending functions check whether the module owns the message it is about to send. If the message is owned by another module, in a queue, currently scheduled, etc., a runtime error will be generated: _not owner of message_."
  Ref: ch-simple-modules, "4.7.3. Broadcasts and Retransmissions".

- **Deleting a scheduled timer is an error.**
  > "It is usually incorrect to simply delete a self-message from the destructor, because it might be in the scheduled events list."
  Ref: ch-simple-modules, "4.3.3. Initialization and Finalization", "Basic Usage".

- **Scheduling in the past: not stated in the pages read.** The manual (4.7.1) and the API pages for cSimpleModule, cEvent and cFutureEventSet say nothing about a target time earlier than the current simulation time.

- **receive(timeout) and wait() are coroutine-only.**
  > "The receive() function accepts an optional _timeout_ parameter (in the form of a _delta_, not an absolute simulation time). If no message arrives within the timeout period, the function returns `nullptr`."
  Ref: ch-simple-modules, "4.7.9. Receiving Messages with activity()". The same section: "It is a runtime error if a message arrives during the wait interval."

### 2.6 The FES as an API object

- **Class description.**
  > "Abstract base class for the future event set (FES), a central data structure for discrete event simulation. FES is also known as FEL (future event list)."
  Ref: https://doc.omnetpp.org/api/classomnetpp_1_1cFutureEventSet.html, class description (which ends "See also cSimulation::getFES()"). The page's "Implemented in" list names `cEventHeap` (reported by the extraction tool).

- **Operations and their one-line descriptions.**
  > "Insert an event into the FES." (`insert`)
  > "Removes and returns the given event in the FES. If the event is not in the FES, returns nullptr." (`remove`)
  > "Removes and return the first event in the FES (the one with the smallest timestamp.) If the FES is empty, it returns nullptr." (`removeFirst`)
  > "Undo for removeFirst(): it puts back an event to the front of the FES." (`putBackFirst`)
  Ref: https://doc.omnetpp.org/api/classomnetpp_1_1cFutureEventSet.html. `peekFirst`, `isEmpty`, `clear`, `getLength`, `get` and `sort` are also listed.

- **Event execution.**
  > "Events are removed from the FES one by one, and processed by invoking their execute() methods."
  Ref: https://doc.omnetpp.org/api/classomnetpp_1_1cEvent.html, class description ("Represents an event in the discrete event simulator.").

### 2.7 Stopping the simulation and time limits

- **endSimulation().**
  > "You can terminate the simulation using the endSimulation() function:"
  > "endSimulation() is rarely needed in practice because you can specify simulation time and CPU time limits in the ini file (see later)."
  Ref: ch-simple-modules, "4.9.1. Normal Termination".

- **The two limit options.**
  > "The length of the simulation can be set with the sim-time-limit and the cpu-time-limit options (the usual time units such as ms, s, m, h, etc. can be used)."
  Ref: https://doc.omnetpp.org/manual/ch-config-sim, "10.2.1. The [General] Section".

- **Option entries.**
  > "Stops the simulation when simulation time reaches the given limit. The default is no limit."
  (`sim-time-limit = <double>, unit=s`)
  > "Stops the simulation when CPU usage has reached the given limit. The default is no limit."
  (`cpu-time-limit = <double>, unit=s`)
  > "Note: To reduce per-event overhead, this time limit is only checked every N events (by default, N=1024)."
  Ref: https://doc.omnetpp.org/manual/appendix-config-options, entries `sim-time-limit` and `cpu-time-limit` (both per-simulation-run settings).

- **Several limits; third limit option.**
  > "If multiple time limits are set simultaneously, the simulation will stop when the first one is reached."
  One-line descriptions in the same section: `sim-time-limit` "Limits the duration for which the simulation should run (in simulation time)."; `cpu-time-limit` "Limits the maximum CPU time that the simulation can use."; `real-time-limit` "Limits the actual duration of the simulation (in real time)."
  Ref: https://doc.omnetpp.org/manual/ch-run-sim, "11.10. Stopping Condition".

- **Errors terminate the run.**
  > "When the simulation encounters an error condition, it can throw a `cRuntimeError` exception to terminate the simulation with an error message."
  Ref: ch-simple-modules, "4.9.2. Raising Errors".

- **finish() is not a cleanup place.**
  > "finish() is used for recording statistics and is only called when the simulation has terminated normally. It does not get called when the simulation stops with an error message."
  Ref: ch-simple-modules, "4.3.3. Initialization and Finalization".

### 2.8 Random numbers, seeding and reproducibility

- **Same seed, same sequence.**
  > "Starting from the same seed, RNGs always produce the same sequence of random numbers."
  > "It is often advantageous for simulations to use random numbers from multiple RNG instances."
  Ref: https://doc.omnetpp.org/manual/ch-sim-lib, "7.3. Random Number Generators".

- **Default generator; independent seeding per stream.**
  > "By default, OMNeT++ uses the Mersenne Twister RNG (MT) by M. Matsumoto and T. Nishimura (Matsumoto and Nishimura 1998)."
  These RNGs are "numbered from 0 to numRNGs−1, and can be seeded independently."
  Ref: https://doc.omnetpp.org/manual/ch-sim-lib, "7.3.1. Mersenne Twister" and "7.3.2. Global and Component-Local RNGs" (second quote verified; first quoted by the extraction tool, not presence-verified).

- **Automatic seed selection and its guarantee.**
  > "Automatic seed selection is used for an RNG if one does not explicitly specify seeds in omnetpp.ini."
  > "For the same run number and RNG number, OMNeT++ always selects the same seed value for any simulation model."
  > "The RNG is initialized from the 32-bit seed value seed=runNumber∗numRngs+rngNumber."
  Ref: https://doc.omnetpp.org/manual/ch-config-sim, "10.5.4. Automatic Seed Selection" ("∗" is the multiplication sign as rendered on the page).

- **seed-set and its default.**
  > "The seed-set key tells the simulation kernel which seed set to use."
  > "The default setting is ${runnumber}:"
  Example line on the page: `seed-set = ${runnumber} # this is the default`
  Ref: https://doc.omnetpp.org/manual/ch-config-sim, "10.4.6. Repeating Runs with Different Seeds".

- **Option entries.**
  `seed-set = <int>, default: ${runnumber}`: "Selects the kth set of automatic random number seeds for the simulation."
  `num-rngs = <int>, default: 1`: "The number of random number generators."
  `rng-class = <string>, default: omnetpp::cMersenneTwister`.
  Ref: https://doc.omnetpp.org/manual/appendix-config-options (seed-set sentence presence-verified; the other two quoted by the extraction tool, not presence-verified).

- **Manual seeding (quoted by the extraction tool, not presence-verified).**
  > "To manually set seeds for the Mersenne Twister RNG, use the seed-k-mt option, where k is the RNG index."
  Ref: https://doc.omnetpp.org/manual/ch-config-sim, "10.5.5. Manual Seed Configuration".

- **Reproducibility statement (partial; the ellipsis is the extraction tool's elision).**
  > "The experiment-measurement-replication labels should be enough to reproduce the same simulation results, given of course that the ini files and the model ... haven't changed."
  Ref: https://doc.omnetpp.org/manual/ch-config-sim, "10.4.7" (section title not captured).

- **Default numeric seed values and the definition of each term in the seed formula: not stated in the pages read** (the page gives only "32-bit seed value" for the formula).

---

## 3. Go `container/heap`

**Read status.** https://pkg.go.dev/container/heap fetched **[raw]** and read fully (package comment, both examples, Fix/Init/Pop/Push/Remove/Interface documentation); its text matches the local source. Local files read fully: `C:\Program Files\Go\src\container\heap\heap.go` (118 lines), `example_pq_test.go`, `example_intheap_test.go`, `heap_test.go`. The directory contains no file named `example_test.go`; the two example files are the ones named here.

- **What a heap is and what a type must implement.**
  > "Package heap provides heap operations for any type that implements heap.Interface. A heap is a tree with the property that each node is the minimum-valued node in its subtree."
  > "The minimum element in the tree is the root, at index 0."
  Ref: `C:\Program Files\Go\src\container\heap\heap.go`, package comment, lines 5-9.

- **Priority queue guidance.**
  > "A heap is a common way to implement a priority queue. To build a priority queue, implement the Heap interface with the (negative) priority as the ordering for the Less method, so Push adds items while Pop removes the highest-priority item from the queue."
  Ref: heap.go, package comment, lines 11-15.

- **heap.Interface composition.**
  ```go
  type Interface interface {
  	sort.Interface
  	Push(x any) // add x as element Len()
  	Pop() any   // remove and return element Len() - 1.
  }
  ```
  Ref: heap.go, `type Interface`, lines 31-35.

- **Push/Pop are for the package to call.**
  > "Note that [Push] and [Pop] in this interface are for package heap's implementation to call. To add and remove things from the heap, use [heap.Push] and [heap.Pop]."
  Ref: heap.go, lines 28-30.

- **Receiver requirement** (the interface text itself does not state one; the example does).
  > "// Push and Pop use pointer receivers because they modify the slice's length, not just its contents."
  Ref: `C:\Program Files\Go\src\container\heap\example_intheap_test.go`, lines 21-22 (methods `func (h *IntHeap) Push(x any)` and `func (h *IntHeap) Pop() any`).

- **Invariant.**
  > "Any type that implements it may be used as a min-heap with the following invariants (established after [Init] has been called or if the data is empty or sorted):"
  `!h.Less(j, i) for 0 <= i < h.Len() and 2*i+1 <= j <= 2*i+2 and j < h.Len()`
  Ref: heap.go, lines 22-26.

- **Thread safety / concurrent use: not stated in the pages read.** None of heap.go, heap_test.go, example_intheap_test.go, example_pq_test.go or the pkg.go.dev page mentions concurrency.

- **Complexity: Init.**
  > "Init establishes the heap invariants required by the other routines in this package. Init is idempotent with respect to the heap invariants and may be called whenever the heap invariants may have been invalidated. The complexity is O(n) where n = h.Len()."
  Ref: heap.go, `func Init`, lines 37-40.

- **Complexity: Push.**
  > "Push pushes the element x onto the heap. The complexity is O(log n) where n = h.Len()."
  Ref: heap.go, `func Push`, lines 49-50.

- **Complexity: Pop.**
  > "Pop removes and returns the minimum element (according to Less) from the heap. The complexity is O(log n) where n = h.Len(). Pop is equivalent to [Remove](h, 0)."
  Ref: heap.go, `func Pop`, lines 56-58.

- **Complexity: Remove; behaviour when the element is not found.**
  > "Remove removes and returns the element at index i from the heap. The complexity is O(log n) where n = h.Len()."
  Ref: heap.go, `func Remove`, lines 66-67. The documentation says nothing about a missing element: `Remove` takes an index, not a value, and out-of-range behaviour is not stated in the pages read. The body (lines 68-77) swaps `i` with the last element, re-heapifies with `down`/`up`, and returns `h.Pop()`.

- **Fix.**
  > "Fix re-establishes the heap ordering after the element at index i has changed its value. Changing the value of the element at index i and then calling Fix is equivalent to, but less expensive than, calling [Remove](h, i) followed by a Push of the new value. The complexity is O(log n) where n = h.Len()."
  Ref: heap.go, `func Fix`, lines 79-82.

- **How the PriorityQueue example compares (no tie-breaker).**
  ```go
  func (pq PriorityQueue) Less(i, j int) bool {
  	// We want Pop to give us the highest, not lowest, priority so we use greater than here.
  	return pq[i].priority > pq[j].priority
  }
  ```
  Ref: `C:\Program Files\Go\src\container\heap\example_pq_test.go`, lines 26-29. `Less` compares `priority` only; the example has no secondary key, so it defines no ordering for equal priorities.

- **Index bookkeeping in the example.**
  `Swap` writes `pq[i].index = i` and `pq[j].index = j`; `Push` sets `item.index = n`; `Pop` sets `old[n-1] = nil  // don't stop the GC from reclaiming the item eventually` and `item.index = -1 // for safety`; `update` calls `heap.Fix(pq, item.index)`.
  Ref: example_pq_test.go, lines 31-59.

- **Deprecation notice:** no deprecation notice present in the page/source read (go1.25.1).

- **Observation from reading the code (not a documentation statement):** ordering is decided solely by `Less` in `up`/`down` (heap.go lines 89-118); nothing preserves arrival order among elements that compare equal, so a FIFO tie-break for equal timestamps has to be encoded as part of `Less`.

---

## 4. Go `math/rand/v2`

**Read status.** https://pkg.go.dev/math/rand/v2 fetched **[raw]** and read fully. The pkg.go.dev page documents a newer Go release than the local toolchain: it lists `func (r *Rand) N` with "added in go1.27.0" and `func (r *Rand) Uint` with "added in go1.23.0", and its package comment contains two sentences that are absent from the go1.25.1 source (noted below). Local files read: `C:\Program Files\Go\src\math\rand\v2\rand.go` (370 lines, fully), `pcg.go` (107 lines, fully), `chacha8.go` (116 lines, fully), `example_test.go` (143 lines, fully), `regress_test.go` lines 1-45, `chacha8_test.go` lines 180-219; in `exp.go` and `normal.go` only the doc comments of `ExpFloat64` and `NormFloat64` were read (via search). A search of the whole directory for `compatib`, `stable`, `will not change`, `may change`, `automatically seeded`, `setseed` and `func (r *Rand) Seed` was run.

- **Package purpose and single-goroutine rule.**
  > "Package rand implements pseudo-random number generators suitable for tasks such as simulation, but it should not be used for security-sensitive work."
  > "Random numbers are generated by a [Source], usually wrapped in a [Rand]. Both types should be used by a single goroutine at a time: sharing among multiple goroutines requires some kind of synchronization."
  Ref: `C:\Program Files\Go\src\math\rand\v2\rand.go`, package comment, lines 5-10.

- **Top-level functions are safe for concurrent use.**
  > "Top-level functions, such as [Float64] and [Int], are safe for concurrent use by multiple goroutines."
  Ref: rand.go, lines 12-13.

- **Predictability warning.**
  > "This package's outputs might be easily predictable regardless of how it's seeded. For random numbers suitable for security-sensitive work, see the [crypto/rand] package."
  Ref: rand.go, lines 15-17.

- **"Automatically seeded": not stated in the pages read.** Neither the package comment on pkg.go.dev nor the go1.25.1 source says that the global functions are automatically seeded. The code shows the global functions use `globalRand = &Rand{src: runtimeSource{}}` and `runtimeSource.Uint64` calls `runtime_rand()` (rand.go lines 254-266).

- **Speed/quality of the two generators: on pkg.go.dev only (newer Go), not in go1.25.1.**
  > "The ChaCha8 source is a general-purpose source resistant to prediction. The PCG source is faster but unfit for security-relevant purposes."
  Ref: https://pkg.go.dev/math/rand/v2, package comment. This sentence pair does not appear in the go1.25.1 `rand.go` package comment (lines 5-17). The generator doc comments themselves (below) contain no speed or quality statement, in either version. Seed robustness: not stated in the pages read.

- **PCG type and constructor.**
  > "A PCG is a PCG generator with 128 bits of internal state. A zero PCG is equivalent to NewPCG(0, 0)."
  > "NewPCG returns a new PCG seeded with the given values."
  Signature: `func NewPCG(seed1, seed2 uint64) *PCG`
  Ref: `C:\Program Files\Go\src\math\rand\v2\pcg.go`, lines 16-26.

- **ChaCha8 type and constructor; seed.**
  > "A ChaCha8 is a ChaCha8-based cryptographically strong random number generator."
  > "NewChaCha8 returns a new ChaCha8 seeded with the given seed."
  Signature: `func NewChaCha8(seed [32]byte) *ChaCha8`
  Ref: `C:\Program Files\Go\src\math\rand\v2\chacha8.go`, lines 13-28. The seed is a fixed-size `[32]byte` (256 bits) array; the documentation says nothing about shorter or longer seeds (not stated in the pages read). `Seed` is described as "Seed resets the ChaCha8 to behave the same way as NewChaCha8(seed)." (chacha8.go lines 30-35).

- **Source interface.**
  ```go
  // A Source is a source of uniformly-distributed
  // pseudo-random uint64 values in the range [0, 1<<64).
  //
  // A Source is not safe for concurrent use by multiple goroutines.
  type Source interface {
  	Uint64() uint64
  }
  ```
  Ref: rand.go, lines 25-31.

- **Rand type and constructor.**
  > "A Rand is a source of random numbers."
  > "New returns a new Rand that uses random values from src to generate other random values."
  The struct holds only `src Source`.
  Ref: rand.go, lines 33-42.

- **Seed method on `*rand.Rand`: none.** There is no `Seed` or `SetSeed` method on `*Rand` in this package (search found no match). Reseeding exists at source level: `func (p *PCG) Seed(seed1, seed2 uint64)` (pcg.go line 29) and `func (c *ChaCha8) Seed(seed [32]byte)` (chacha8.go line 31).

- **Exported methods of `Rand` declared in rand.go (go1.25.1).** `Int64`, `Uint32`, `Uint64`, `Int32`, `Int`, `Uint`, `Int64N`, `Uint64N`, `Int32N`, `Uint32N`, `IntN`, `UintN`, `Float64`, `Float32`, `Perm`, `Shuffle` (unexported: `uint64n`, `uint32n`). Declared in other files: `ExpFloat64` (`exp.go` line 30), `NormFloat64` (`normal.go` line 37). Top-level functions mirror these; the top-level generic `N[Int intType](n Int) Int` is at rand.go line 323 (the pkg.go.dev page marks only the method `(r *Rand) N` as "added in go1.27.0").

- **How `PCG.Seed(seed1, seed2)` uses its arguments.**
  ```go
  // Seed resets the PCG to behave the same way as NewPCG(seed1, seed2).
  func (p *PCG) Seed(seed1, seed2 uint64) {
  	p.hi = seed1
  	p.lo = seed2
  }
  ```
  `NewPCG` is `return &PCG{seed1, seed2}` (lines 24-26). There are no comments inside either body; the doc comment is the only comment. `seed1` becomes the high 64 bits and `seed2` the low 64 bits of the 128-bit state.
  Ref: pcg.go, lines 23-32.

- **State (0,0).** It is a valid, documented state: "A zero PCG is equivalent to NewPCG(0, 0)." (pcg.go line 17). The code has no check for it. From reading `next()` (lines 59-83; comment `// state = state * mul + inc` at line 75): the first call multiplies the state by a 128-bit constant and adds a non-zero 128-bit increment (`incHi = 6364136223846793005`, `incLo = 1442695040888963407`), so the state leaves zero on the first step (observation from the code, not a documentation statement).

- **Output function** (comment at lines 96-100): `// DXSM "double xorshift multiply"` with `const cheapMul = 0xda942042e4dd58b5`.
  Ref: pcg.go, `func (p *PCG) Uint64`, lines 85-106.

- **CRITICAL: stability of generated sequences across Go versions.** No sentence about this exists in the package documentation read: neither the pkg.go.dev page nor the go1.25.1 package comment says that the default source may change, nor that `NewPCG`/`NewChaCha8` outputs are fixed. The search terms `compatib`, `stable`, `will not change` and `may change` have no match in any non-test file of the package. The only related first-party text is in test-file comments:
  > "// Test that random number sequences generated by a specific seed do not change from version to version."
  > "// Do NOT make changes to the golden outputs. If bugs need to be fixed in the underlying code, find ways to fix them that do not affect the outputs."
  Ref: `C:\Program Files\Go\src\math\rand\v2\regress_test.go`, lines 5-10.
  > "// Golden output test to make sure algorithm never changes, so that its use in math/rand/v2 stays stable."
  Ref: `C:\Program Files\Go\src\math\rand\v2\chacha8_test.go`, lines 198-199.
  > "// These tests serve as an example but also make sure we don't change the output of the random number generator when given a fixed seed."
  Ref: `C:\Program Files\Go\src\math\rand\v2\example_test.go`, lines 16-17.
  These are test-file comments expressing intent, not a documented compatibility guarantee. A formal statement was not found in the pages read.

- **Explicit generator versus top-level functions.**
  > "// Typically a non-fixed seed should be used, such as Uint64(), Uint64(). Using a fixed seed will produce the same output on every run."
  Ref: example_test.go, lines 49-50, inside `r := rand.New(rand.NewPCG(1, 2))` (line 51). No sentence recommending explicit `rand.New` generators over the top-level functions was found (not stated in the pages read); the source only labels the top-level group with the comment `/* Top-level convenience functions */` (rand.go lines 250-252).

- **Float64.**
  > "Float64 returns, as a float64, a pseudo-random number in the half-open interval [0.0,1.0)."
  Ref: rand.go, lines 207-208 (body: `float64(r.Uint64()<<11>>11) / (1 << 53)`).

- **Int64N.**
  > "Int64N returns, as an int64, a non-negative pseudo-random number in the half-open interval [0,n). It panics if n <= 0."
  Ref: rand.go, lines 62-64.

- **Uint64.**
  > "Uint64 returns a pseudo-random 64-bit value as a uint64."
  Ref: rand.go, lines 50-51.

- **ExpFloat64.**
  > "ExpFloat64 returns an exponentially distributed float64 in the range (0, +math.MaxFloat64] with an exponential distribution whose rate parameter (lambda) is 1 and whose mean is 1/lambda (1)."
  Ref: `C:\Program Files\Go\src\math\rand\v2\exp.go`, lines 23-30 (rescaling is `sample = ExpFloat64() / desiredRateParameter`).

- **NormFloat64.**
  > "NormFloat64 returns a normally distributed float64 in the range -math.MaxFloat64 through +math.MaxFloat64 inclusive, with standard normal distribution (mean = 0, stddev = 1)."
  Ref: `C:\Program Files\Go\src\math\rand\v2\normal.go`, lines 30-37 (rescaling is `sample = NormFloat64() * desiredStdDev + desiredMean`).

- **Bounded integers consume a variable number of draws (observation from the code).** `uint64n` masks when `n` is a power of two, otherwise multiplies and may retry: `for lo < thresh { hi, lo = bits.Mul64(r.Uint64(), n) }` (rand.go lines 119-126). The count depends on the values drawn, but it is fully determined by the seed.
  Ref: rand.go, `func (r *Rand) uint64n`, lines 81-127.

---

## 5. Go `testing`

**Read status.** https://pkg.go.dev/testing fetched **[extracted]** and read partially: the package comment and the doc comments of `B`, `ReportAllocs`, `ResetTimer`, `StartTimer`, `StopTimer`, `T.Run`, `T.Parallel`, `T.Cleanup`, `T.Helper`, `T.Errorf`, `T.Fatalf`, `T.Skip`, `F.Add` and the start of `F.Fuzz` (the extraction was cut off inside `F.Fuzz`). Every quoted passage was then taken from, and matches, the local source except where a difference is noted. Local files: `C:\Program Files\Go\src\testing\` has no `doc.go`; the package comment is in `testing.go`. Read: `testing.go` lines 1-420 (full package comment, lines 5-398), 876-1325 and 1636-1975 (2725 lines in total; the remainder not read); `fuzz.go` fully (745 lines); `benchmark.go` lines 1-589 of 1021; `run_example.go` fully (66 lines).

- **Benchmark signature and the -bench flag.**
  > "Functions of the form func BenchmarkXxx(*testing.B) are considered benchmarks, and are executed by the "go test" command when its -bench flag is provided. Benchmarks are run sequentially."
  Ref: `C:\Program Files\Go\src\testing\testing.go`, package comment, "# Benchmarks", lines 62-67. Flag registration: `flag.String("test.bench", "", "run only benchmarks matching \`regexp\`")` (`benchmark.go` line 26).

- **What B.N is (b.N-style benchmarks).**
  > "In this style of benchmark, the benchmark function must run the target code b.N times. The benchmark function is called multiple times with b.N adjusted until the benchmark function lasts long enough to be timed reliably. This also means any setup done before the loop may be run several times."
  > "New benchmarks should prefer using [B.Loop], which is more robust and more efficient."
  Ref: testing.go, "# b.N-style benchmarks", lines 130-134 and 147-148. The field is declared as `N int` with no doc comment of its own (`benchmark.go` line 98); `B.Loop` is documented with "After Loop returns false, b.N contains the total number of iterations that ran, so the benchmark may use b.N to compute other average metrics." (`benchmark.go` lines 488-489).

- **B type.**
  > "B is a type passed to [Benchmark] functions to manage benchmark timing and control the number of iterations."
  Ref: `C:\Program Files\Go\src\testing\benchmark.go`, lines 81-93.

- **ReportAllocs.**
  > "ReportAllocs enables malloc statistics for this benchmark. It is equivalent to setting -test.benchmem, but it only affects the benchmark function that calls ReportAllocs."
  Ref: benchmark.go, lines 189-191.

- **ResetTimer.**
  > "ResetTimer zeroes the elapsed benchmark time and memory allocation counters and deletes user-reported metrics. It does not affect whether the timer is running."
  Ref: benchmark.go, lines 163-165.

- **StartTimer.**
  > "StartTimer starts timing a test. This function is called automatically before a benchmark starts, but it can also be used to resume timing after a call to [B.StopTimer]."
  Ref: benchmark.go, lines 135-137.

- **StopTimer.**
  > "StopTimer stops timing a test. This can be used to pause the timer while performing steps that you don't want to measure."
  Ref: benchmark.go, lines 149-150.

- **T.Run.**
  > "Run runs f as a subtest of t called name. It runs f in a separate goroutine and blocks until f returns or calls t.Parallel to become a parallel test. Run reports whether f succeeded (or at least did not fail before calling t.Parallel)."
  > "Run may be called simultaneously from multiple goroutines, but all such calls must return before the outer test function for t returns."
  Ref: testing.go, `func (t *T) Run`, lines 1942-1947.

- **T.Parallel (go1.25.1 wording).**
  > "Parallel signals that this test is to be run in parallel with (and only with) other parallel tests. When a test is run multiple times due to use of -test.count or -test.cpu, multiple instances of a single test never run in parallel with each other."
  Ref: testing.go, lines 1659-1662. Difference noted: the pkg.go.dev page text returned for this method reads "Parallel signals that this test is to be run in parallel with (and only with) other parallel tests, and pauses until all non-parallel tests have finished." (newer Go release).

- **Parallel subtests and the parent.**
  > "Subtests can also be used to control parallelism. A parent test will only complete once all of its subtests complete."
  > "Run does not return until parallel subtests have completed, providing a way to clean up after a group of parallel tests"
  Ref: testing.go, package comment, "# Subtests and Sub-benchmarks", lines 340-341 and 354-355.

- **T.Cleanup.**
  > "Cleanup registers a function to be called when the test (or subtest) and all its subtests complete. Cleanup functions will be called in last added, first called order."
  Ref: testing.go, lines 1284-1286.

- **T.Helper.**
  > "Helper marks the calling function as a test helper function. When printing file and line information, that function will be skipped. Helper may be called simultaneously from multiple goroutines."
  Ref: testing.go, lines 1260-1262.

- **T.Errorf.**
  > "Errorf is equivalent to Logf followed by Fail."
  Ref: testing.go, line 1201.

- **T.Fatalf.**
  > "Fatalf is equivalent to Logf followed by FailNow."
  Ref: testing.go, line 1215.

- **T.Skip and SkipNow.**
  > "Skip is equivalent to Log followed by SkipNow."
  > "SkipNow must be called from the goroutine running the test, not from other goroutines created during the test. Calling SkipNow does not stop those other goroutines."
  Ref: testing.go, line 1222 and lines 1241-1243.

- **Which goroutine may end the test.**
  > "A test ends when its Test function returns or calls any of the methods [T.FailNow], [T.Fatal], [T.Fatalf], [T.SkipNow], [T.Skip], or [T.Skipf]. Those methods, as well as the [T.Parallel] method, must be called only from the goroutine running the Test function."
  Ref: testing.go, `type T`, lines 918-921.

- **FailNow from a non-test goroutine.**
  > "FailNow marks the function as having failed and stops its execution by calling [runtime.Goexit] (which then runs all deferred calls in the current goroutine). Execution will continue at the next test or benchmark. FailNow must be called from the goroutine running the test or benchmark function, not from other goroutines created during the test. Calling FailNow does not stop those other goroutines."
  Ref: testing.go, `func (c *common) FailNow`, lines 979-986. `Fail` and `Log` after the test has completed panic: `panic("Fail in goroutine after " + c.name + " has completed")` (line 960) and `panic("Log in goroutine after " + c.name + " has completed: " + s)` (line 1030).

- **Panics in a goroutine other than the test goroutine: not stated in the documentation read.** The package comment and method docs do not describe it. The only related texts are the fuzzing paragraph "The fuzz target may signal that it's found a problem the same way tests do: by calling [T.Fail] (or any method that calls it like [T.Error] or [T.Fatal]) or by panicking." (testing.go lines 250-252) and an implementation comment inside `tRunner`: "If this happens in a normal test, print output but continue panicking. tRunner is called in its own goroutine, so this terminates the process." (lines 1791-1792; a code comment, not package documentation).

- **Fuzz test signature.**
  > "Functions of the form func FuzzXxx(*testing.F) are considered fuzz tests."
  Ref: testing.go, "# Fuzzing", lines 213-217. Type doc: "F is a type passed to fuzz tests." (`fuzz.go` lines 54-68).

- **F.Add.**
  > "Add will add the arguments to the seed corpus for the fuzz test. This will be a no-op if called after or within the fuzz target, and args must match the arguments for the fuzz target."
  Ref: `C:\Program Files\Go\src\testing\fuzz.go`, lines 150-152 (implementation panics with "testing: unsupported type to Add %v" for other types, lines 153-162).

- **F.Fuzz: contract.**
  > "Fuzz runs the fuzz function, ff, for fuzz testing. If ff fails for a set of arguments, those arguments will be added to the seed corpus."
  > "ff must be a function with no return value whose first argument is [*T] and whose remaining arguments are the types to be fuzzed."
  Ref: fuzz.go, lines 185-189.

- **F.Fuzz: supported argument types.**
  > "The following types are allowed: []byte, string, bool, byte, rune, float32, float64, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64. More types may be supported in the future."
  Ref: fuzz.go, lines 194-196. The `supportedTypes` map (lines 165-183) contains exactly these.

- **F.Fuzz: determinism requirement.**
  > "This function should be fast and deterministic, and its behavior should not depend on shared state. No mutable input arguments, or pointers to them, should be retained between executions of the fuzz function, as the memory backing them may be mutated during a subsequent invocation. ff must not modify the underlying data of the arguments provided by the fuzzing engine."
  Ref: fuzz.go, lines 202-206.

- **F.Fuzz: when it returns; call exactly once.**
  > "When fuzzing, F.Fuzz does not return until a problem is found, time runs out (set with -fuzztime), or the test process is interrupted by a signal. F.Fuzz should be called exactly once, unless [F.Skip] or [F.Fail] is called beforehand."
  Ref: fuzz.go, lines 208-210 (calling it twice panics: "testing: F.Fuzz called more than once", line 213).

- **Engine, coverage guidance and mutation.**
  > "When fuzzing is enabled (by setting the -fuzz flag to a regular expression that matches a specific fuzz test), the fuzz target is called with arguments generated by repeatedly making random changes to the seed inputs. On supported platforms, 'go test' compiles the test executable with fuzzing coverage instrumentation. The fuzzing engine uses that instrumentation to find and cache inputs that expand coverage, increasing the likelihood of finding bugs."
  Ref: testing.go, "# Fuzzing", lines 253-259.

- **Seed corpus and regression tests.**
  > "A fuzz test maintains a seed corpus, or a set of inputs which are run by default, and can seed input generation. Seed inputs may be registered by calling [F.Add] or by storing files in the directory testdata/fuzz/<Name> (where <Name> is the name of the fuzz test) within the package containing the fuzz test."
  > "These seed inputs can also serve as regression tests for bugs identified through fuzzing."
  Ref: testing.go, lines 237-244.

- **Where failing inputs are written.**
  > "If the fuzz target fails for a given input, the fuzzing engine writes the inputs that caused the failure to a file in the directory testdata/fuzz/<Name> within the package directory. This file later serves as a seed input. If the file can't be written at that location (for example, because the directory is read-only), the fuzzing engine writes the file to the fuzz cache directory within the build cache instead."
  Ref: testing.go, lines 259-264. The message printed by the coordinator is `Failing input written to %s` followed by `To re-run:\ngo test -run=%s/%s` where the last component is `filepath.Base(crashPath)` (`fuzz.go` lines 372-377); `corpusDir = "testdata/fuzz"` (`fuzz.go` line 39).

- **Plain `go test` runs the seed corpus only.**
  > "When fuzzing is disabled, the fuzz target is called with the seed inputs registered with [F.Add] and seed inputs from testdata/fuzz/<Name>. In this mode, the fuzz test acts much like a regular test, with subtests started with [F.Fuzz] instead of [T.Run]."
  Ref: testing.go, lines 266-269. Implementation comment: "Fuzzing is not enabled, or will be done later. Only run the seed corpus now." (`fuzz.go` lines 403-404).

- **The term "generated corpus": not stated in the testing package source read.** The package uses "seed corpus" and "fuzz cache directory within the build cache"; the flag `test.fuzzcachedir` is described as "directory where interesting fuzzing inputs are stored (for use only by cmd/go)" (`fuzz.go` line 26).

- **Fuzz flags as defined in the source.**
  > `matchFuzz = flag.String("test.fuzz", "", "run the fuzz test matching \`regexp\`")`
  > `flag.Var(&fuzzDuration, "test.fuzztime", "time to spend fuzzing; default is to run indefinitely")`
  > `flag.Var(&minimizeDuration, "test.fuzzminimizetime", "time to spend minimizing a value after finding a failing input")`
  Ref: fuzz.go, `initFuzzFlags`, lines 21-28. The minimisation default is `minimizeDuration = durationOrCountFlag{d: 60 * time.Second, allowZero: true}` (line 33).

- **-fuzz must match exactly one target.**
  > "runFuzzing runs the fuzz test matching the pattern for -fuzz. Only one such fuzz test must match. This will run the fuzzing engine to generate and mutate new inputs against the fuzz target."
  The code refuses otherwise: `testing: will not fuzz, -fuzz matches more than one fuzz test: %v` (lines 598-601).
  Ref: fuzz.go, lines 556-561 and 598-601.

- **T.Parallel has no effect while fuzzing.**
  > "// T.Parallel has no effect when fuzzing. Multiple processes may run in parallel, but only one input can run at a time per process so we can attribute crashes to specific inputs."
  Ref: testing.go, lines 1674-1676 (code comment); `barrier: nil, // T.Parallel has no effect when fuzzing.` (`fuzz.go` line 607).

- **A panic while fuzzing is treated as a normal failure.**
  > "// If this happens while fuzzing, recover from the panic and treat it like a normal failure. It's important that the process keeps running in order to find short inputs that cause panics."
  Ref: testing.go, `tRunner`, lines 1794-1796 (code comment).

- **-run can address a single seed-corpus entry.**
  > "The -run argument can also be used to run a specific value in the seed corpus, for debugging."
  Example on the page: `go test -run=FuzzFoo/9ddb952d9814`
  Ref: testing.go, lines 332-335.

---

## 6. Go fuzzing guide (go.dev/doc/security/fuzz/)

**Read status.** https://go.dev/doc/security/fuzz/ read fully as **[raw]** page text (title "Go Fuzzing - The Go Programming Language"); sections Overview, Writing fuzz tests (Requirements, Suggestions), Running fuzz tests, Command line output, Failing input, Custom settings, Corpus file format, Resources, Glossary. One direct request to this URL timed out; a later request with the **[extracted]** fetch tool returned the Overview, Writing fuzz tests, Running fuzz tests (first paragraphs), Failing input and Custom settings sections, and their text agrees with the raw text. The remaining sections (Command line output, Corpus file format, Resources, Glossary) are quoted from the raw text only.

- **Definition of fuzzing.**
  > "Fuzzing is a type of automated testing which continuously manipulates inputs to a program to find bugs. Go fuzzing uses coverage guidance to intelligently walk through the code being fuzzed to find and report failures to the user."
  Ref: https://go.dev/doc/security/fuzz/, "Overview".

- **"Four components": not stated as a list in the pages read.** The page says "Below is an example of a fuzz test, highlighting its main components." and shows the example only as an image; its alt text names the parts: "Example code showing the overall fuzz test, with a fuzz target within it. Before the fuzz target is a corpus addition with f.Add, and the parameters of the fuzz target are highlighted as the fuzzing arguments."
  Ref: go.dev/doc/security/fuzz/, "Overview".

- **Requirements for a fuzz test.**
  > "A fuzz test must be a function named like `FuzzXxx`, which accepts only a `*testing.F`, and has no return value."
  > "There must be exactly one fuzz target per fuzz test."
  > "All seed corpus entries must have types which are identical to the fuzzing arguments, in the same order."
  Ref: go.dev/doc/security/fuzz/, "Writing fuzz tests", "Requirements".

- **Supported argument types.**
  > "The fuzzing arguments can only be the following types:" followed by the list `string`, `[]byte`; `int`, `int8`, `int16`, `int32`/`rune`, `int64`; `uint`, `uint8`/`byte`, `uint16`, `uint32`, `uint64`; `float32`, `float64`; `bool`.
  Ref: go.dev/doc/security/fuzz/, "Writing fuzz tests", "Requirements".

- **Suggestions (speed, determinism, no shared state).**
  > "Fuzz targets should be fast and deterministic so the fuzzing engine can work efficiently, and new failures and code coverage can be easily reproduced."
  > "Since the fuzz target is invoked in parallel across multiple workers and in nondeterministic order, the state of a fuzz target should not persist past the end of each call, and the behavior of a fuzz target should not depend on global state."
  Ref: go.dev/doc/security/fuzz/, "Writing fuzz tests", "Suggestions".

- **Two modes of running.**
  > "There are two modes of running your fuzz test: as a unit test (default `go test`), or with fuzzing (`go test -fuzz=FuzzTestName`)."
  > "Fuzz tests are run much like a unit test by default. Each seed corpus entry will be tested against the fuzz target, reporting any failures before exiting."
  Ref: go.dev/doc/security/fuzz/, "Running fuzz tests".

- **Enabling fuzzing; other tests run first.**
  > "To enable fuzzing, run `go test` with the `-fuzz` flag, providing a regex matching a single fuzz test. By default, all other tests in that package will run before fuzzing begins."
  > "Note that it is up to you to decide how long to run fuzzing. It is very possible that an execution of fuzzing could run indefinitely if it doesn’t find any errors."
  Ref: go.dev/doc/security/fuzz/, "Running fuzz tests".

- **Platform requirement.**
  > "Fuzzing should be run on a platform that supports coverage instrumentation (currently AMD64 and ARM64) so that the corpus can meaningfully grow as it runs, and more code can be covered while fuzzing."
  Ref: go.dev/doc/security/fuzz/, "Running fuzz tests", Note.

- **How the engine proceeds while fuzzing.**
  > "While fuzzing is in progress, the fuzzing engine generates new inputs and runs them against the provided fuzz target. By default, it continues to run until a failing input is found, or the user cancels the process (e.g. with Ctrl^C)."
  Ref: go.dev/doc/security/fuzz/, "Running fuzz tests", "Command line output".

- **Coverage guidance: baseline, "interesting" inputs.**
  > "To gather baseline coverage, the fuzzing engine executes both the seed corpus and the generated corpus, to ensure that no errors occurred and to understand the code coverage the existing corpus already provides."
  > "For an input to be “interesting”, it must expand the code coverage beyond what the existing generated corpus can reach."
  Ref: go.dev/doc/security/fuzz/, "Running fuzz tests", "Command line output".

- **Glossary: coverage guidance, mutator, fuzzing engine.**
  > "coverage guidance: A method of fuzzing which uses expansions in code coverage to determine which corpus entries are worth keeping for future use."
  > "mutator: A tool used while fuzzing which randomly manipulates corpus entries before passing them to a fuzz target."
  > "fuzzing engine: A tool that manages fuzzing, including maintaining the corpus, invoking the mutator, identifying new coverage, and reporting failures."
  Ref: go.dev/doc/security/fuzz/, "Glossary".

- **Failing inputs become regression tests.**
  > "The fuzzing engine wrote this failing input to the seed corpus for that fuzz test, and it will now be run by default with `go test`, serving as a regression test once the bug has been fixed."
  Sample output on the page: `Failing input written to testdata/fuzz/FuzzFoo/a878c3134fe0404d44eb1e662e5d8d4a24beb05c3d68354903670ff65513ff49`
  Ref: go.dev/doc/security/fuzz/, "Running fuzz tests", "Failing input". (The section is titled "Failing input", singular; there is no "Failing inputs" section.)

- **What counts as a failure; minimisation.**
  > "A failure may occur while fuzzing for several reasons:" (a panic in the code or the test; the fuzz target called `t.Fail`; "A non-recoverable error occurred, such as an `os.Exit` or stack overflow."; "The fuzz target took too long to complete. Currently, the timeout for an execution of a fuzz target is 1 second.")
  > "If an error occurs, the fuzzing engine will attempt to minimize the input to the smallest possible and most human readable value which will still produce an error."
  Ref: go.dev/doc/security/fuzz/, "Running fuzz tests", "Failing input".

- **Corpus locations and terminology.**
  > "generated corpus: A corpus which is maintained by the fuzzing engine over time while fuzzing to keep track of progress. It is stored in `$GOCACHE`/fuzz. These entries are only used while fuzzing."
  > "seed corpus: A user-provided corpus for a fuzz test which can be used to guide the fuzzing engine. It is composed of the corpus entries provided by f.Add calls within the fuzz test, and the files in the testdata/fuzz/{FuzzTestName} directory within the package. These entries are run by default with `go test`, whether fuzzing or not."
  Ref: go.dev/doc/security/fuzz/, "Glossary".

- **Corpus file format.**
  > "Corpus files are encoded in a special format. This is the same format for both the seed corpus, and the generated corpus."
  Example on the page: first line `go test fuzz v1`, then `[]byte("hello\\xbd\\xb2=\\xbc ⌘")` and `int64(572293)`.
  Ref: go.dev/doc/security/fuzz/, "Corpus file format".

- **The only code example on the page that uses f.Add and f.Fuzz.**
  ```
  f.Fuzz(func(*testing.T, []byte, int64) {})
  ```
  ```
  f.Add([]byte("hello\\xbd\\xb2=\\xbc ⌘"), int64(572293))
  ```
  Ref: go.dev/doc/security/fuzz/, "Corpus file format".

- **String-reversing example: not present in the page read.** The overview example is an image; the page contains no Go code that reverses a string. (A complete textual fuzz example, `FuzzHex`, exists in the `testing` package documentation quoted in section 5: testing.go lines 221-235.)

- **"Limitations" section: not present in the page read.** The limitations stated in prose are the indeterminate duration, the platform requirement, the 1-second per-execution timeout, and "Currently, setting -cpu during fuzzing has no effect."

- **Command to run fuzzing.**
  ```
  $ go test -fuzz={FuzzTestName}
  ```
  Ref: go.dev/doc/security/fuzz/, "Running fuzz tests", "Custom settings".

- **-fuzztime, -fuzzminimizetime, -parallel.**
  > "-fuzztime: the total time or number of iterations that the fuzz target will be executed before exiting, default indefinitely."
  > "-fuzzminimizetime: the time or number of iterations that the fuzz target will be executed during each minimization attempt, default 60sec. You can completely disable minimization by setting -fuzzminimizetime 0 when fuzzing."
  > "-parallel: the number of fuzzing processes running at once, default $GOMAXPROCS. Currently, setting -cpu during fuzzing has no effect."
  Ref: go.dev/doc/security/fuzz/, "Running fuzz tests", "Custom settings".

- **Engine resources (memory, goroutine counts): not stated in the pages read.** The page gives only the `-parallel` statement above and the note that workers are used; it says nothing about memory limits or goroutine counts.

---

## Inaccessible sources

No required source was left unread. For completeness:

- **Transient fetch errors (all resolved by retrying):** the first request for https://doc.omnetpp.org/manual/ch-simple-modules returned "Error while extracting response"; requests for ch-config-sim, ch-sim-lib and ch-run-sim returned "Too many requests in progress" once each; one direct request to https://go.dev/doc/security/fuzz/ timed out.
- **URLs that were tried but do not exist** (my own wrong guesses before the index links were extracted, not sources): https://doc.omnetpp.org/manual/ch-simulation-library and https://doc.omnetpp.org/manual/ch-configuring-simulations. The real pages are `ch-sim-lib` and `ch-config-sim`.
- **Linked but not fetched:** the single-page manual (https://doc.omnetpp.org/manual/sp/index) and the PDF (https://doc.omnetpp.org/pdf/SimulationManual.pdf), both linked from the index; the OMNeT++ chapters Introduction, The NED Language, Message Definitions, Graphics, Building Simulation Programs, Result Recording, Eventlog, Testing, Customizing and Extending, Embedding the Simulation Kernel and all appendices other than Configuration Options; the API pages for cSimulation, cModule, cRNG, cMersenneTwister and SimTime; the ns-3 API documentation for the individual Scheduler classes.
- **Partially read (see Read status in each section):** OMNeT++ ch-config-sim, appendix-config-options, ch-run-sim, ch-sim-lib, ch-parallel-exec and the four API class pages; local `testing.go` (about 1200 of 2725 lines), `benchmark.go` (589 of 1021 lines), `exp.go` and `normal.go` (doc comments only).
- **Version caveat:** pkg.go.dev pages show the latest Go release, not go1.25.1. Differences found: `math/rand/v2` package comment (two extra sentences) and `(r *Rand) N` (added in go1.27.0); `testing` `T.Parallel` wording.

## Questions the sources did not answer

1. **ns-3:** an explicit absolute-time scheduling call is not shown (only `Simulator::Schedule` with a delay and the `ScheduleNow`/`ScheduleDestroy` variants); no execution-count limit and no random-seeding material on the Events and Simulator page.
2. **OMNeT++ default scheduling priority value:** not stated in the pages read (manual sections 4.1.3 and 5.1-5.2 and the cEvent/cMessage API pages).
3. **OMNeT++ zero priority:** not stated; only "smaller numeric value is executed first".
4. **OMNeT++ caveat about using priority:** only "This field is rarely used in practice." and "must not be modified while the event is scheduled".
5. **OMNeT++ scheduling a message in the past:** not stated in the pages read.
6. **OMNeT++ sentence saying events are executed "one at a time":** not found; the closest statements are quoted in 2.4.
7. **OMNeT++ default numeric seed values and the definition of the terms in the seed formula:** not stated in the pages read (only "32-bit seed value").
8. **container/heap thread safety:** not stated anywhere in the package or on pkg.go.dev.
9. **container/heap `Remove` when the element is not found:** not stated (the function is index-based; out-of-range behaviour is undocumented).
10. **math/rand/v2 "automatically seeded":** not stated.
11. **math/rand/v2 cross-version sequence stability (the requested "exact sentences"):** not present in the package documentation on pkg.go.dev or in the go1.25.1 source; only test-file comments in `regress_test.go`, `chacha8_test.go` and `example_test.go` express the intent. A normative statement would have to be looked up in another first-party document (for example the Go release notes), which was not read here.
12. **math/rand/v2 recommendation to prefer explicit `rand.New` generators:** not stated; only the example comment about fixed and non-fixed seeds.
13. **math/rand/v2 ChaCha8 seed length handling:** not stated (the parameter is a fixed `[32]byte`).
14. **testing: panics in a goroutine other than the test goroutine:** no documentation statement; only the `tRunner` code comment quoted in section 5.
15. **testing: the term "generated corpus"** is not used in the testing package source read (it is defined in the fuzzing guide's Glossary).
16. **Fuzzing guide: the string-reversing example, a "Limitations" section, a "Failing inputs" (plural) section and engine resource limits (memory, goroutines):** not present in the page read; the "four components" appear only in a figure.
