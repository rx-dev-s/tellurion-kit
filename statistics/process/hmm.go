package process

import (
	"fmt"
	"math"
	"sort"
)

const (
	// defaultHMMMaxStates caps the BIC search when the caller does not fix the
	// state count.
	defaultHMMMaxStates = 5
	// maxHMMStates is the hard ceiling on the state count: the expectation
	// maximisation is O(n·K²) per iteration and an unbounded K turns a typo
	// into an hour of work.
	maxHMMStates = 10
	// defaultHMMMaxIterations caps the Baum-Welch iterations of one restart.
	defaultHMMMaxIterations = 500
	// defaultHMMTolerance is the relative log-likelihood gain that counts as
	// convergence. It is deliberately not machine precision: expectation
	// maximisation converges linearly, and on a flat optimum (one Gaussian fitted
	// with two states) demanding 1e-9 costs an order of magnitude more
	// iterations for a change no report can see.
	defaultHMMTolerance = 1e-8
	// defaultHMMRestarts is the number of deterministic initialisations tried
	// per state count. No random numbers are involved: restart r is the r-th
	// point of a fixed grid (see initializeHMM).
	defaultHMMRestarts = 3
	// defaultHMMMinOccupancy is the share of the historical window a state must
	// explain before its parameters are considered identified.
	defaultHMMMinOccupancy = 0.02

	// hmmVarianceFloorRatio floors every emission variance at this fraction of
	// the pooled variance of the same dimension. Without the floor a state can
	// collapse onto one observation and the density becomes numerically
	// infinite.
	hmmVarianceFloorRatio = 1e-6
	// hmmTransitionFloor keeps the transition matrix strictly positive so the
	// log-space recursions never evaluate log(0); rows are renormalised after
	// flooring.
	hmmTransitionFloor = 1e-12
	// hmmWeightFloor does the same for the initial state distribution.
	hmmWeightFloor = 1e-12
	// hmmIdenticalMeanWidth and hmmIdenticalVarianceRatio define when two
	// states are the same Gaussian in every dimension: means closer than
	// 0.1% of a pooled standard deviation and variances within 1%.
	hmmIdenticalMeanWidth     = 1e-3
	hmmIdenticalVarianceRatio = 1.01

	// defaultHMMMeanDriftThreshold is how far (in pooled standard deviations)
	// the emission means of two consecutive re-estimations may move before the
	// state definition is called unstable.
	defaultHMMMeanDriftThreshold = 0.5
	// defaultHMMTransitionDriftThreshold is the same for the transition matrix,
	// measured in probability units (largest absolute entry change).
	defaultHMMTransitionDriftThreshold = 0.5
)

// HMMOptions configures FitHMM and HMMRollingStability.
//
// Window is required and has no default: the estimator only ever sees the
// trailing Window observations that existed at the as-of index, never the full
// sample. That is the point of the as-of argument — a fit made for one date
// must stay identical when later data arrives.
//
// Every other field falls back to its documented default when left at zero.
type HMMOptions struct {
	// States fixes the number of hidden states. Zero asks the fit to select the
	// count by BIC over 1..MaxStates.
	States int `json:"states"`
	// MaxStates bounds the BIC search (default 5, at most 10).
	MaxStates int `json:"max_states"`
	// Window is the length of the trailing historical window the fit is
	// restricted to. Required.
	Window int `json:"window"`
	// MaxIterations bounds the Baum-Welch iterations of one restart
	// (default 500).
	MaxIterations int `json:"max_iterations"`
	// Tolerance is the relative log-likelihood gain that stops the iteration
	// (default 1e-8).
	Tolerance float64 `json:"tolerance"`
	// Restarts is the number of deterministic initialisations per state count
	// (default 3).
	Restarts int `json:"restarts"`
	// MinOccupancy is the share of the window a state must explain to count as
	// identified (default 0.02).
	MinOccupancy float64 `json:"min_occupancy"`
}

// normalized fills the defaults and rejects configurations that cannot be
// estimated, so every later step can trust the values it reads.
func (o HMMOptions) normalized() (HMMOptions, error) {
	if o.Window <= 0 {
		return o, fmt.Errorf("%w: the historical window must be > 0 (the fit never sees the full sample implicitly), got %d",
			ErrInvalidInput, o.Window)
	}
	if o.States < 0 {
		return o, fmt.Errorf("%w: the state count cannot be negative, got %d", ErrInvalidInput, o.States)
	}
	if o.MaxStates == 0 {
		o.MaxStates = defaultHMMMaxStates
	}
	if o.MaxStates < 1 || o.MaxStates > maxHMMStates {
		return o, fmt.Errorf("%w: MaxStates must be in [1, %d], got %d", ErrInvalidInput, maxHMMStates, o.MaxStates)
	}
	if o.States > o.MaxStates {
		return o, fmt.Errorf("%w: States %d exceeds MaxStates %d", ErrInvalidInput, o.States, o.MaxStates)
	}
	if o.MaxIterations == 0 {
		o.MaxIterations = defaultHMMMaxIterations
	}
	if o.MaxIterations < 1 {
		return o, fmt.Errorf("%w: MaxIterations must be > 0, got %d", ErrInvalidInput, o.MaxIterations)
	}
	if o.Tolerance == 0 {
		o.Tolerance = defaultHMMTolerance
	}
	if !isFinite(o.Tolerance) || o.Tolerance < 0 {
		return o, fmt.Errorf("%w: Tolerance must be finite and > 0, got %v", ErrInvalidInput, o.Tolerance)
	}
	if o.Restarts == 0 {
		o.Restarts = defaultHMMRestarts
	}
	if o.Restarts < 1 {
		return o, fmt.Errorf("%w: Restarts must be > 0, got %d", ErrInvalidInput, o.Restarts)
	}
	if o.MinOccupancy == 0 {
		o.MinOccupancy = defaultHMMMinOccupancy
	}
	if !isFinite(o.MinOccupancy) || o.MinOccupancy <= 0 || o.MinOccupancy >= 1 {
		return o, fmt.Errorf("%w: MinOccupancy must be in (0, 1), got %v", ErrInvalidInput, o.MinOccupancy)
	}
	return o, nil
}

// HMMCandidate is the best converged restart of one state count. It exists so
// a report can quote why a count lost the BIC comparison instead of showing
// only the winner.
type HMMCandidate struct {
	// States is the state count this candidate was fitted with.
	States int `json:"states"`
	// LogLikelihood is the best converged log-likelihood of that count.
	LogLikelihood float64 `json:"log_likelihood"`
	// BIC is -2·logLikelihood + free·ln(n); the selected count minimises it.
	// It is +Inf when no restart converged.
	BIC float64 `json:"bic"`
	// Iterations is the iteration count of the winning restart.
	Iterations int `json:"iterations"`
	// Restart is the index of the winning deterministic initialisation; -1
	// means no restart converged.
	Restart int `json:"restart"`
	// Converged reports whether at least one restart reached the tolerance.
	Converged bool `json:"converged"`
}

// HMMFit is a fitted Gaussian hidden Markov model:
//
//	P(state_1 = j) = Weights[j]
//	P(state_t = j | state_{t-1} = i) = Transitions[i][j]
//	observation_t | state_t = j ~ N(Means[j], diag(Variances[j]))
//
// States are canonically ordered: state 0 has the smallest mean on dimension 0,
// ties are broken by variance and then by weight. The ordering is what makes two
// fits — and two re-estimations — comparable at all; without it the labels of a
// hidden model are arbitrary.
type HMMFit struct {
	// States is the number of hidden states (the BIC selection when the caller
	// did not fix it).
	States int `json:"states"`
	// Dimensions is the observation width the fit expects.
	Dimensions int `json:"dimensions"`
	// Weights is the initial state distribution (length States, sums to 1).
	Weights []float64 `json:"weights"`
	// Means holds one row per state, one column per dimension.
	Means [][]float64 `json:"means"`
	// Variances holds the diagonal emission variances, same shape as Means.
	Variances [][]float64 `json:"variances"`
	// Transitions is the row-stochastic transition matrix.
	Transitions [][]float64 `json:"transitions"`
	// LogLikelihood is the Gaussian log-likelihood of the historical window at
	// the fitted parameters. Compare fits on the same window only.
	LogLikelihood float64 `json:"log_likelihood"`
	// BIC is the selection criterion of the returned fit.
	BIC float64 `json:"bic"`
	// Iterations is the Baum-Welch iteration count of the winning restart.
	Iterations int `json:"iterations"`
	// Restart is the deterministic initialisation index that won.
	Restart int `json:"restart"`
	// Window is the number of observations the fit used.
	Window int `json:"window"`
	// WindowStart is the index of the first observation of the window in the
	// input series.
	WindowStart int `json:"window_start"`
	// AsOf is the exclusive end index the fit was restricted to.
	AsOf int `json:"as_of"`
	// SampleSize equals Window; kept explicit for report symmetry.
	SampleSize int `json:"sample_size"`
	// PooledStdDev is the standard deviation of each dimension over the
	// historical window. It is the unit drift is measured in.
	PooledStdDev []float64 `json:"pooled_std_dev"`
	// Selection lists the best candidate of every state count that was tried.
	Selection []HMMCandidate `json:"selection,omitempty"`
}

// HMMFilterResult is the causal state inference of a fitted model.
type HMMFilterResult struct {
	// States is the state count of the fit.
	States int `json:"states"`
	// Dimensions is the observation width of the fit.
	Dimensions int `json:"dimensions"`
	// Observations is the number of filtered observations.
	Observations int `json:"observations"`
	// Filtered[t][j] is P(state_t = j | observation_1..observation_t): only
	// past and current observations enter, never the future.
	Filtered [][]float64 `json:"filtered"`
	// LogLikelihood is the log-likelihood of the filtered series.
	LogLikelihood float64 `json:"log_likelihood"`
}

// HMMRollingOptions configures HMMRollingStability. Zero values fall back to
// the documented defaults; Window defaults to HMMOptions.Window and Step to a
// fifth of it.
type HMMRollingOptions struct {
	// Window is the trailing window length of every re-estimation.
	Window int `json:"window"`
	// Step is how many observations separate two re-estimation ends. It is the
	// re-estimation frequency the documentation must state.
	Step int `json:"step"`
	// MeanDriftThreshold is the largest acceptable move of the emission means,
	// in pooled standard deviations of the newer window.
	MeanDriftThreshold float64 `json:"mean_drift_threshold"`
	// TransitionDriftThreshold is the largest acceptable move of any transition
	// probability, in probability units.
	TransitionDriftThreshold float64 `json:"transition_drift_threshold"`
}

// HMMRefit is one re-estimation inside a rolling stability run.
type HMMRefit struct {
	WindowStart   int         `json:"window_start"`
	WindowEnd     int         `json:"window_end"`
	States        int         `json:"states"`
	LogLikelihood float64     `json:"log_likelihood"`
	Means         [][]float64 `json:"means"`
	Transitions   [][]float64 `json:"transitions"`
}

// HMMStability is the verdict of the rolling re-estimation check. Usable is
// true only when every consecutive pair of re-estimations kept the state count,
// moved the emission means by at most MeanDriftThreshold pooled standard
// deviations and moved no transition probability by more than
// TransitionDriftThreshold.
type HMMStability struct {
	// Usable is the single answer callers branch on.
	Usable bool `json:"usable"`
	// Reasons lists, in plain text, every check that failed. Empty when usable.
	Reasons []string `json:"reasons,omitempty"`
	// Refits holds the re-estimations in chronological order.
	Refits []HMMRefit `json:"refits"`
	// MeanDrift is the largest mean move observed, in pooled standard
	// deviations of the newer window.
	MeanDrift float64 `json:"mean_drift"`
	// TransitionDrift is the largest transition-probability move observed.
	TransitionDrift float64 `json:"transition_drift"`
	// MeanDriftThreshold and TransitionDriftThreshold record the thresholds the
	// verdict was made with, so a report does not have to guess them.
	MeanDriftThreshold       float64 `json:"mean_drift_threshold"`
	TransitionDriftThreshold float64 `json:"transition_drift_threshold"`
	// DriftWindowStart is the window start of the re-estimation where MeanDrift
	// was observed.
	DriftWindowStart int `json:"drift_window_start"`
}

// FitHMM estimates a Gaussian hidden Markov model on the trailing historical
// window that existed at asOf: observations[asOf-Options.Window:asOf].
//
// The estimator is Baum-Welch expectation maximisation in log space, started
// from Options.Restarts deterministic initialisations per state count; the
// state count is chosen by BIC unless Options.States fixes it. Nothing about
// the procedure depends on iteration order of a map or on wall-clock numbers,
// so the same window and options always produce bit-identical parameters.
//
// Errors, in which case no parameters are returned:
//   - ErrInvalidInput for malformed observations or options;
//   - ErrInsufficientData when the window is shorter than minObservations or
//     longer than the observations visible at asOf;
//   - ErrNotConverged when no restart of any state count reached Tolerance;
//   - ErrNotIdentified when the converged fit cannot be told apart from a
//     degenerate one (a state with no occupancy, a dimension with no
//     dispersion, two states that are the same Gaussian).
func FitHMM(observations [][]float64, asOf int, options HMMOptions) (HMMFit, error) {
	opts, err := options.normalized()
	if err != nil {
		return HMMFit{}, err
	}
	if asOf <= 0 || asOf > len(observations) {
		return HMMFit{}, fmt.Errorf("%w: as-of index must be in [1, %d], got %d",
			ErrInvalidInput, len(observations), asOf)
	}
	if opts.Window > asOf {
		return HMMFit{}, fmt.Errorf("%w: window %d exceeds the %d observations visible at as-of %d",
			ErrInsufficientData, opts.Window, asOf, asOf)
	}
	if opts.Window < minObservations {
		return HMMFit{}, fmt.Errorf("%w: a hidden Markov fit needs a window of at least %d observations, got %d",
			ErrInsufficientData, minObservations, opts.Window)
	}

	window := observations[asOf-opts.Window : asOf]
	dimensions, err := checkObservations(window, "observations")
	if err != nil {
		return HMMFit{}, err
	}
	pooledMean, pooledVariance, err := pooledMoments(window, dimensions)
	if err != nil {
		return HMMFit{}, err
	}

	stateCounts := []int{opts.States}
	if opts.States == 0 {
		stateCounts = make([]int, 0, opts.MaxStates)
		for states := 1; states <= opts.MaxStates; states++ {
			stateCounts = append(stateCounts, states)
		}
	}

	selection := make([]HMMCandidate, 0, len(stateCounts))
	var bestParams hmmParams
	var bestCandidate HMMCandidate
	found := false

	for _, states := range stateCounts {
		candidate := HMMCandidate{
			States:        states,
			LogLikelihood: math.Inf(-1),
			BIC:           math.Inf(1),
			Restart:       -1,
		}
		var candidateParams hmmParams
		for restart := 0; restart < opts.Restarts; restart++ {
			start := initializeHMM(window, dimensions, pooledMean, pooledVariance, states, restart)
			params, logLikelihood, iterations, converged := start.em(window, pooledVariance, opts.MaxIterations, opts.Tolerance)
			if !converged || !isFinite(logLikelihood) {
				continue
			}
			bic := hmmBIC(logLikelihood, states, dimensions, len(window))
			if candidate.Restart < 0 || logLikelihood > candidate.LogLikelihood {
				candidate = HMMCandidate{
					States:        states,
					LogLikelihood: logLikelihood,
					BIC:           bic,
					Iterations:    iterations,
					Restart:       restart,
					Converged:     true,
				}
				candidateParams = params
			}
		}
		selection = append(selection, candidate)
		if candidate.Restart < 0 {
			continue
		}
		if !found || candidate.BIC < bestCandidate.BIC ||
			(candidate.BIC == bestCandidate.BIC && candidate.States < bestCandidate.States) {
			bestParams = candidateParams
			bestCandidate = candidate
			found = true
		}
	}

	if !found {
		return HMMFit{}, fmt.Errorf(
			"%w: Baum-Welch reached neither tolerance %v nor a finite log-likelihood in %d iterations for any of %d state count(s) with %d restart(s) on %d observations; no parameters returned",
			ErrNotConverged, opts.Tolerance, opts.MaxIterations, len(stateCounts), opts.Restarts, len(window))
	}

	bestParams = bestParams.relabeled(bestParams.canonicalRanking())
	if err := identifyHMM(bestParams, window, pooledVariance, opts.MinOccupancy); err != nil {
		return HMMFit{}, err
	}

	pooledStdDev := make([]float64, dimensions)
	for d := 0; d < dimensions; d++ {
		pooledStdDev[d] = math.Sqrt(pooledVariance[d])
	}

	return HMMFit{
		States:        bestParams.states,
		Dimensions:    dimensions,
		Weights:       append([]float64(nil), bestParams.weights...),
		Means:         copyMatrix(bestParams.means),
		Variances:     copyMatrix(bestParams.variances),
		Transitions:   copyMatrix(bestParams.transitions),
		LogLikelihood: bestCandidate.LogLikelihood,
		BIC:           bestCandidate.BIC,
		Iterations:    bestCandidate.Iterations,
		Restart:       bestCandidate.Restart,
		Window:        len(window),
		WindowStart:   asOf - opts.Window,
		AsOf:          asOf,
		SampleSize:    len(window),
		PooledStdDev:  pooledStdDev,
		Selection:     selection,
	}, nil
}

// Filter runs the causal forward recursion of the fitted model over
// observations and returns P(state_t = j | observation_1..observation_t).
// No backward or smoothing pass is involved, so filtering a prefix yields the
// same rows as filtering the whole series, bit for bit.
//
// Errors: ErrInvalidInput when the fit carries no usable parameters or the
// observations do not match the fit width; ErrNotIdentified when the recursion
// collapses (all state probabilities vanish).
func (f HMMFit) Filter(observations [][]float64) (HMMFilterResult, error) {
	params, err := f.params()
	if err != nil {
		return HMMFilterResult{}, err
	}
	dimensions, err := checkObservations(observations, "observations")
	if err != nil {
		return HMMFilterResult{}, err
	}
	if dimensions != params.dimensions {
		return HMMFilterResult{}, fmt.Errorf("%w: the fit was made on %d dimension(s), the observations have %d",
			ErrInvalidInput, params.dimensions, dimensions)
	}

	emissions := params.logEmissions(observations)
	alpha, logLikelihood := forwardLog(emissions, logOfMatrix(params.transitions), logOfVector(params.weights))
	if !isFinite(logLikelihood) {
		return HMMFilterResult{}, fmt.Errorf("%w: the filtered log-likelihood is not finite (%v)", ErrNotIdentified, logLikelihood)
	}

	filtered := make([][]float64, len(observations))
	for t := range observations {
		row := make([]float64, params.states)
		largest := math.Inf(-1)
		for j := 0; j < params.states; j++ {
			if alpha[t][j] > largest {
				largest = alpha[t][j]
			}
		}
		if !isFinite(largest) {
			return HMMFilterResult{}, fmt.Errorf("%w: no state carries mass at observation %d", ErrNotIdentified, t)
		}
		var total float64
		for j := 0; j < params.states; j++ {
			row[j] = math.Exp(alpha[t][j] - largest)
			total += row[j]
		}
		if !(total > 0) {
			return HMMFilterResult{}, fmt.Errorf("%w: no state carries mass at observation %d", ErrNotIdentified, t)
		}
		for j := 0; j < params.states; j++ {
			row[j] /= total
		}
		filtered[t] = row
	}

	return HMMFilterResult{
		States:        params.states,
		Dimensions:    params.dimensions,
		Observations:  len(observations),
		Filtered:      filtered,
		LogLikelihood: logLikelihood,
	}, nil
}

// HMMRollingStability re-estimates the model on consecutive historical windows
// ending at asOf, asOf-Step, asOf-2·Step … and compares each pair of neighbours.
// It is the anti-overfitting guard of the hidden Markov slice: a state
// definition that moves more than the thresholds between re-estimations is
// reported unusable instead of being shipped as if it were stable.
//
// Errors: ErrInvalidInput for malformed options; ErrInsufficientData when fewer
// than two windows fit before the start of the series; otherwise any error of
// the underlying FitHMM call, prefixed with the as-of index that failed.
func HMMRollingStability(observations [][]float64, asOf int, options HMMOptions, rolling HMMRollingOptions) (HMMStability, error) {
	opts, rolling, err := prepareHMMRolling(options, rolling, asOf, len(observations))
	if err != nil {
		return HMMStability{}, err
	}
	ends, err := rollingWindowEnds(asOf, rolling)
	if err != nil {
		return HMMStability{}, err
	}
	fits, err := fitRollingWindows(observations, ends, opts, rolling.Window)
	if err != nil {
		return HMMStability{}, err
	}
	return assembleStability(fits, rolling), nil
}

// prepareHMMRolling 归一化并校验选项；缺省值只在这一处落地。
func prepareHMMRolling(options HMMOptions, rolling HMMRollingOptions, asOf, observationCount int) (HMMOptions, HMMRollingOptions, error) {
	opts, err := options.normalized()
	if err != nil {
		return HMMOptions{}, HMMRollingOptions{}, err
	}
	if asOf <= 0 || asOf > observationCount {
		return HMMOptions{}, HMMRollingOptions{}, fmt.Errorf("%w: as-of index must be in [1, %d], got %d",
			ErrInvalidInput, observationCount, asOf)
	}
	if rolling.Window == 0 {
		rolling.Window = opts.Window
	}
	if rolling.Window < minObservations {
		return HMMOptions{}, HMMRollingOptions{}, fmt.Errorf("%w: a re-estimation window needs at least %d observations, got %d",
			ErrInsufficientData, minObservations, rolling.Window)
	}
	if rolling.Window > asOf {
		return HMMOptions{}, HMMRollingOptions{}, fmt.Errorf("%w: re-estimation window %d exceeds the %d observations visible at as-of %d",
			ErrInsufficientData, rolling.Window, asOf, asOf)
	}
	if rolling.Step < 0 {
		return HMMOptions{}, HMMRollingOptions{}, fmt.Errorf("%w: Step cannot be negative, got %d", ErrInvalidInput, rolling.Step)
	}
	if rolling.Step == 0 {
		rolling.Step = rolling.Window / 5
		if rolling.Step < 1 {
			rolling.Step = 1
		}
	}
	if rolling.MeanDriftThreshold == 0 {
		rolling.MeanDriftThreshold = defaultHMMMeanDriftThreshold
	}
	if rolling.TransitionDriftThreshold == 0 {
		rolling.TransitionDriftThreshold = defaultHMMTransitionDriftThreshold
	}
	if !isFinite(rolling.MeanDriftThreshold) || rolling.MeanDriftThreshold <= 0 ||
		!isFinite(rolling.TransitionDriftThreshold) || rolling.TransitionDriftThreshold <= 0 {
		return HMMOptions{}, HMMRollingOptions{}, fmt.Errorf("%w: drift thresholds must be finite and > 0, got %v / %v",
			ErrInvalidInput, rolling.MeanDriftThreshold, rolling.TransitionDriftThreshold)
	}
	return opts, rolling, nil
}

// rollingWindowEnds 由新到旧生成窗口终点，再反转为由旧到新。
func rollingWindowEnds(asOf int, rolling HMMRollingOptions) ([]int, error) {
	// Window ends, newest first, bounded so a Step of 1 over a long series does
	// not turn a report into an unbounded refit loop.
	const maxReestimations = 200
	ends := make([]int, 0, 8)
	for end := asOf; end-rolling.Window >= 0 && len(ends) < maxReestimations; end -= rolling.Step {
		ends = append(ends, end)
	}
	if len(ends) < 2 {
		return nil, fmt.Errorf(
			"%w: rolling re-estimation needs at least two windows, the %d observations before as-of %d hold only one window of %d",
			ErrInsufficientData, asOf, asOf, rolling.Window)
	}
	for i, j := 0, len(ends)-1; i < j; i, j = i+1, j-1 {
		ends[i], ends[j] = ends[j], ends[i]
	}
	return ends, nil
}

// fitRollingWindows 在每个窗口终点重估一次；错误带上失败窗口的 as-of。
func fitRollingWindows(observations [][]float64, ends []int, opts HMMOptions, window int) ([]HMMFit, error) {
	opts.Window = window
	fits := make([]HMMFit, len(ends))
	for i, end := range ends {
		fit, err := FitHMM(observations, end, opts)
		if err != nil {
			return nil, fmt.Errorf("re-estimation at as-of %d: %w", end, err)
		}
		fits[i] = fit
	}
	return fits, nil
}

// assembleStability 把各窗口的拟合结果压成报告，并逐对比较漂移。
func assembleStability(fits []HMMFit, rolling HMMRollingOptions) HMMStability {
	report := HMMStability{
		Usable:                   true,
		MeanDriftThreshold:       rolling.MeanDriftThreshold,
		TransitionDriftThreshold: rolling.TransitionDriftThreshold,
	}
	for _, fit := range fits {
		report.Refits = append(report.Refits, HMMRefit{
			WindowStart:   fit.WindowStart,
			WindowEnd:     fit.AsOf,
			States:        fit.States,
			LogLikelihood: fit.LogLikelihood,
			Means:         copyMatrix(fit.Means),
			Transitions:   copyMatrix(fit.Transitions),
		})
	}

	for i := 1; i < len(fits); i++ {
		previous, current := fits[i-1], fits[i]
		if previous.States != current.States {
			report.Usable = false
			report.Reasons = append(report.Reasons, fmt.Sprintf(
				"state count changed from %d (as-of %d) to %d (as-of %d), so the re-estimated states cannot be compared",
				previous.States, previous.AsOf, current.States, current.AsOf))
			continue
		}

		var meanDrift float64
		for d := 0; d < current.Dimensions; d++ {
			scale := current.PooledStdDev[d]
			if !(scale > 0) {
				report.Usable = false
				report.Reasons = append(report.Reasons, fmt.Sprintf(
					"dimension %d of the window ending at %d has no dispersion, drift cannot be scaled", d, current.AsOf))
				continue
			}
			for j := 0; j < current.States; j++ {
				gap := math.Abs(current.Means[j][d]-previous.Means[j][d]) / scale
				if gap > meanDrift {
					meanDrift = gap
				}
			}
		}

		var transitionDrift float64
		for i := 0; i < current.States; i++ {
			for j := 0; j < current.States; j++ {
				gap := math.Abs(current.Transitions[i][j] - previous.Transitions[i][j])
				if gap > transitionDrift {
					transitionDrift = gap
				}
			}
		}

		if meanDrift > report.MeanDrift {
			report.MeanDrift = meanDrift
			report.DriftWindowStart = current.WindowStart
		}
		if transitionDrift > report.TransitionDrift {
			report.TransitionDrift = transitionDrift
		}
		if meanDrift > rolling.MeanDriftThreshold {
			report.Usable = false
			report.Reasons = append(report.Reasons, fmt.Sprintf(
				"emission means moved %.3f pooled standard deviations between as-of %d and %d (threshold %.3f)",
				meanDrift, previous.AsOf, current.AsOf, rolling.MeanDriftThreshold))
		}
		if transitionDrift > rolling.TransitionDriftThreshold {
			report.Usable = false
			report.Reasons = append(report.Reasons, fmt.Sprintf(
				"a transition probability moved %.3f between as-of %d and %d (threshold %.3f)",
				transitionDrift, previous.AsOf, current.AsOf, rolling.TransitionDriftThreshold))
		}
	}

	return report
}

// hmmParams is the mutable form of a fit used by the estimator. It is never
// exposed: callers only see HMMFit, whose slices are owned copies.
type hmmParams struct {
	states      int
	dimensions  int
	weights     []float64
	means       [][]float64
	variances   [][]float64
	transitions [][]float64
}

// params validates the exported fit and returns a deep copy. A fit that was
// zero-valued, hand-edited into a non-stochastic matrix, or built for another
// width is rejected here rather than producing plausible-looking probabilities.
func (f HMMFit) params() (hmmParams, error) {
	if f.States < 1 || len(f.Weights) != f.States || len(f.Means) != f.States ||
		len(f.Variances) != f.States || len(f.Transitions) != f.States {
		return hmmParams{}, fmt.Errorf("%w: the fit carries no parameters; call FitHMM first", ErrInvalidInput)
	}
	dimensions := len(f.Means[0])
	if dimensions < 1 {
		return hmmParams{}, fmt.Errorf("%w: the fit has no emission dimensions", ErrInvalidInput)
	}
	p := newHMMParams(f.States, dimensions)
	for j := 0; j < f.States; j++ {
		if len(f.Means[j]) != dimensions || len(f.Variances[j]) != dimensions || len(f.Transitions[j]) != f.States {
			return hmmParams{}, fmt.Errorf("%w: state %d has inconsistent row lengths", ErrInvalidInput, j)
		}
		if !isFinite(f.Weights[j]) || f.Weights[j] <= 0 {
			return hmmParams{}, fmt.Errorf("%w: weight %d is not a positive probability (%v)", ErrInvalidInput, j, f.Weights[j])
		}
		p.weights[j] = f.Weights[j]
		var rowSum float64
		for k := 0; k < f.States; k++ {
			value := f.Transitions[j][k]
			if !isFinite(value) || value < 0 || value > 1 {
				return hmmParams{}, fmt.Errorf("%w: transition %d→%d is not a probability (%v)", ErrInvalidInput, j, k, value)
			}
			rowSum += value
			p.transitions[j][k] = value
		}
		if math.Abs(rowSum-1) > 1e-6 {
			return hmmParams{}, fmt.Errorf("%w: transition row %d sums to %v, not 1", ErrInvalidInput, j, rowSum)
		}
		for d := 0; d < dimensions; d++ {
			if !isFinite(f.Means[j][d]) || !isFinite(f.Variances[j][d]) || !(f.Variances[j][d] > 0) {
				return hmmParams{}, fmt.Errorf("%w: state %d dimension %d has an unusable Gaussian (%v, %v)",
					ErrInvalidInput, j, d, f.Means[j][d], f.Variances[j][d])
			}
			p.means[j][d] = f.Means[j][d]
			p.variances[j][d] = f.Variances[j][d]
		}
	}
	return p, nil
}

func newHMMParams(states, dimensions int) hmmParams {
	return hmmParams{
		states:      states,
		dimensions:  dimensions,
		weights:     make([]float64, states),
		means:       newMatrix(states, dimensions),
		variances:   newMatrix(states, dimensions),
		transitions: newMatrix(states, states),
	}
}

func newMatrix(rows, columns int) [][]float64 {
	out := make([][]float64, rows)
	for i := range out {
		out[i] = make([]float64, columns)
	}
	return out
}

func copyMatrix(in [][]float64) [][]float64 {
	out := make([][]float64, len(in))
	for i, row := range in {
		out[i] = append([]float64(nil), row...)
	}
	return out
}

// relabeled returns a copy with the states reordered by order: new index i
// takes old index order[i].
func (p hmmParams) relabeled(order []int) hmmParams {
	out := newHMMParams(p.states, p.dimensions)
	for newIndex, oldIndex := range order {
		out.weights[newIndex] = p.weights[oldIndex]
		for d := 0; d < p.dimensions; d++ {
			out.means[newIndex][d] = p.means[oldIndex][d]
			out.variances[newIndex][d] = p.variances[oldIndex][d]
		}
	}
	for newI, oldI := range order {
		for newJ, oldJ := range order {
			out.transitions[newI][newJ] = p.transitions[oldI][oldJ]
		}
	}
	return out
}

// canonicalRanking sorts the states by ascending mean on dimension 0, then by
// ascending total variance, then by descending weight. The tie-breaks make the
// order total for any fit that survived identifyHMM.
func (p hmmParams) canonicalRanking() []int {
	type key struct {
		index    int
		mean     float64
		variance float64
		weight   float64
	}
	keys := make([]key, p.states)
	for j := 0; j < p.states; j++ {
		var variance float64
		for d := 0; d < p.dimensions; d++ {
			variance += p.variances[j][d]
		}
		keys[j] = key{index: j, mean: p.means[j][0], variance: variance, weight: p.weights[j]}
	}
	sort.SliceStable(keys, func(a, b int) bool {
		if keys[a].mean != keys[b].mean {
			return keys[a].mean < keys[b].mean
		}
		if keys[a].variance != keys[b].variance {
			return keys[a].variance < keys[b].variance
		}
		return keys[a].weight > keys[b].weight
	})
	order := make([]int, p.states)
	for i, k := range keys {
		order[i] = k.index
	}
	return order
}

// initializeHMM builds restart r of the deterministic initialisation grid.
//
// Restart 0 puts the emission means at the empirical quantiles of each
// dimension and uses the pooled variance. Later restarts spread the means on an
// equally spaced grid of 0.5·r pooled standard deviations and shrink the
// variances, so a fit that stalls in a boundary optimum has different starting
// points to escape from. No random numbers are drawn: the grid is a function of
// the historical window alone.
func initializeHMM(window [][]float64, dimensions int, pooledMean, pooledVariance []float64, states, restart int) hmmParams {
	p := newHMMParams(states, dimensions)
	for j := 0; j < states; j++ {
		p.weights[j] = 1 / float64(states)
	}

	varianceScale := 1.0
	if restart > 0 {
		varianceScale = 0.25 + 0.25*float64(restart)
	}
	for j := 0; j < states; j++ {
		for d := 0; d < dimensions; d++ {
			mean := pooledMean[d]
			if states > 1 {
				if restart == 0 {
					mean = quantileOfColumn(window, d, (float64(j)+0.5)/float64(states))
				} else {
					position := -1 + 2*float64(j)/float64(states-1)
					mean = pooledMean[d] + 0.5*float64(restart)*math.Sqrt(pooledVariance[d])*position
				}
			}
			p.means[j][d] = mean
			p.variances[j][d] = pooledVariance[d] * varianceScale
			if !(p.variances[j][d] > 0) {
				p.variances[j][d] = pooledVariance[d]
			}
		}
	}

	if states == 1 {
		p.transitions[0][0] = 1
		return p
	}
	diagonal := 0.7
	if restart%2 == 1 {
		diagonal = 1 / float64(states)
	}
	offDiagonal := (1 - diagonal) / float64(states-1)
	for i := 0; i < states; i++ {
		for j := 0; j < states; j++ {
			if i == j {
				p.transitions[i][j] = diagonal
			} else {
				p.transitions[i][j] = offDiagonal
			}
		}
	}
	return p
}

// quantileOfColumn returns the q-quantile of one column, by nearest rank on a
// sorted copy. Ties keep a deterministic value because only the value is read.
func quantileOfColumn(window [][]float64, dimension int, q float64) float64 {
	column := make([]float64, len(window))
	for i, row := range window {
		column[i] = row[dimension]
	}
	sort.Float64s(column)
	index := int(q * float64(len(column)-1))
	if index < 0 {
		index = 0
	}
	if index >= len(column) {
		index = len(column) - 1
	}
	return column[index]
}

// em runs Baum-Welch from p and reports whether it converged. The iteration is
// a function of the window, the initialisation and the tolerance only: every
// sum is accumulated in index order over slices, never over a map.
func (p hmmParams) em(window [][]float64, pooledVariance []float64, maxIterations int, tolerance float64) (hmmParams, float64, int, bool) {
	previous := math.Inf(-1)
	for iteration := 1; iteration <= maxIterations; iteration++ {
		emissions := p.logEmissions(window)
		logTransitions := logOfMatrix(p.transitions)
		alpha, logLikelihood := forwardLog(emissions, logTransitions, logOfVector(p.weights))
		if !isFinite(logLikelihood) {
			return p, logLikelihood, iteration, false
		}
		if iteration > 1 && math.Abs(logLikelihood-previous) <= tolerance*math.Max(1, math.Abs(previous)) {
			return p, logLikelihood, iteration, true
		}
		beta := backwardLog(emissions, logTransitions)
		gamma, occupancy, xi, ok := posteriors(alpha, beta, logTransitions, emissions, logLikelihood)
		if !ok {
			return p, logLikelihood, iteration, false
		}
		next, ok := p.maximize(window, gamma, occupancy, xi, pooledVariance)
		if !ok {
			return p, logLikelihood, iteration, false
		}
		p = next
		previous = logLikelihood
	}
	return p, previous, maxIterations, false
}

// maximize is the M-step.
func (p hmmParams) maximize(window [][]float64, gamma [][]float64, occupancy []float64, xi [][]float64, pooledVariance []float64) (hmmParams, bool) {
	next := newHMMParams(p.states, p.dimensions)

	// Initial distribution: posterior at the first observation, floored so the
	// next recursion never evaluates log(0).
	var weightSum float64
	for j := 0; j < p.states; j++ {
		next.weights[j] = math.Max(gamma[0][j], hmmWeightFloor)
		weightSum += next.weights[j]
	}
	for j := 0; j < p.states; j++ {
		next.weights[j] /= weightSum
	}

	// Transition matrix: expected transitions out of each state, floored and
	// renormalised to stay row-stochastic.
	for i := 0; i < p.states; i++ {
		var rowSum float64
		for j := 0; j < p.states; j++ {
			rowSum += xi[i][j]
		}
		if !(rowSum > 0) {
			return hmmParams{}, false
		}
		var floored float64
		for j := 0; j < p.states; j++ {
			next.transitions[i][j] = math.Max(xi[i][j]/rowSum, hmmTransitionFloor)
			floored += next.transitions[i][j]
		}
		for j := 0; j < p.states; j++ {
			next.transitions[i][j] /= floored
		}
	}

	// Emission parameters: responsibility-weighted moments, variance floored at
	// a fraction of the pooled variance.
	for j := 0; j < p.states; j++ {
		mass := occupancy[j]
		if !(mass > 0) || !isFinite(mass) {
			return hmmParams{}, false
		}
		for d := 0; d < p.dimensions; d++ {
			var mean float64
			for t := range window {
				mean += gamma[t][j] * window[t][d]
			}
			mean /= mass
			if !isFinite(mean) {
				return hmmParams{}, false
			}
			var variance float64
			for t := range window {
				delta := window[t][d] - mean
				variance += gamma[t][j] * delta * delta
			}
			variance /= mass
			if floor := hmmVarianceFloorRatio * pooledVariance[d]; variance < floor {
				variance = floor
			}
			if !isFinite(variance) || !(variance > 0) {
				return hmmParams{}, false
			}
			next.means[j][d] = mean
			next.variances[j][d] = variance
		}
	}

	return next, true
}

// identifyHMM rejects fits that a report could not defend: a state with almost
// no occupancy, a dimension without dispersion, two states that are the same
// Gaussian. All of these converge happily and all of them are meaningless.
func identifyHMM(p hmmParams, window [][]float64, pooledVariance []float64, minOccupancy float64) error {
	_, occupancy, logLikelihood, ok := p.posteriorsOf(window)
	if !ok || !isFinite(logLikelihood) {
		return fmt.Errorf("%w: the fitted log-likelihood is not finite (%v)", ErrNotIdentified, logLikelihood)
	}
	for j := 0; j < p.states; j++ {
		share := occupancy[j] / float64(len(window))
		if share < minOccupancy {
			return fmt.Errorf("%w: state %d is occupied by %.4f of the historical window, below the identification floor %.4f",
				ErrNotIdentified, j, share, minOccupancy)
		}
	}
	for j := 0; j < p.states; j++ {
		for d := 0; d < p.dimensions; d++ {
			if !(p.variances[j][d] > 0) || !isFinite(p.variances[j][d]) {
				return fmt.Errorf("%w: state %d dimension %d variance is not positive (%v)",
					ErrNotIdentified, j, d, p.variances[j][d])
			}
		}
	}
	for i := 0; i < p.states; i++ {
		for j := i + 1; j < p.states; j++ {
			identical := true
			for d := 0; d < p.dimensions; d++ {
				width := hmmIdenticalMeanWidth * math.Sqrt(pooledVariance[d])
				if math.Abs(p.means[i][d]-p.means[j][d]) > width {
					identical = false
					break
				}
				low, high := p.variances[i][d], p.variances[j][d]
				if low > high {
					low, high = high, low
				}
				if high/low > hmmIdenticalVarianceRatio {
					identical = false
					break
				}
			}
			if identical {
				return fmt.Errorf("%w: states %d and %d have the same Gaussian emission; the model is a relabelling of itself",
					ErrNotIdentified, i, j)
			}
		}
	}
	return nil
}

// posteriorsOf runs one E-step and returns the state responsibilities.
func (p hmmParams) posteriorsOf(window [][]float64) ([][]float64, []float64, float64, bool) {
	emissions := p.logEmissions(window)
	logTransitions := logOfMatrix(p.transitions)
	alpha, logLikelihood := forwardLog(emissions, logTransitions, logOfVector(p.weights))
	if !isFinite(logLikelihood) {
		return nil, nil, logLikelihood, false
	}
	beta := backwardLog(emissions, logTransitions)
	gamma, occupancy, _, ok := posteriors(alpha, beta, logTransitions, emissions, logLikelihood)
	return gamma, occupancy, logLikelihood, ok
}

// logEmissions returns the log density of every observation under every state.
func (p hmmParams) logEmissions(window [][]float64) [][]float64 {
	out := make([][]float64, len(window))
	for t, observation := range window {
		row := make([]float64, p.states)
		for j := 0; j < p.states; j++ {
			row[j] = p.logEmission(j, observation)
		}
		out[t] = row
	}
	return out
}

// logEmission is the diagonal Gaussian log density of one observation in one
// state.
func (p hmmParams) logEmission(state int, observation []float64) float64 {
	var total float64
	for d := 0; d < p.dimensions; d++ {
		variance := p.variances[state][d]
		delta := observation[d] - p.means[state][d]
		total += math.Log(2*math.Pi*variance) + delta*delta/variance
	}
	return -0.5 * total
}

func logOfVector(values []float64) []float64 {
	out := make([]float64, len(values))
	for i, value := range values {
		out[i] = math.Log(value)
	}
	return out
}

func logOfMatrix(in [][]float64) [][]float64 {
	out := make([][]float64, len(in))
	for i, row := range in {
		out[i] = logOfVector(row)
	}
	return out
}

// forwardLog is the scaled-free forward recursion in log space. Log space is
// what makes it safe: a long window drives the joint log-likelihood far below
// the smallest positive float, but never overflows or underflows the
// accumulator, and the result is a deterministic function of the inputs.
func forwardLog(emissions [][]float64, logTransitions [][]float64, logWeights []float64) ([][]float64, float64) {
	n := len(emissions)
	states := len(logWeights)
	alpha := make([][]float64, n)
	first := make([]float64, states)
	for j := 0; j < states; j++ {
		first[j] = logWeights[j] + emissions[0][j]
	}
	alpha[0] = first

	for t := 1; t < n; t++ {
		previous := alpha[t-1]
		row := make([]float64, states)
		for j := 0; j < states; j++ {
			row[j] = logSumExpTransition(previous, logTransitions, j) + emissions[t][j]
		}
		alpha[t] = row
	}
	return alpha, logSumExp(alpha[n-1])
}

// logSumExpTransition returns log(Σ_i previous[i]·exp(logTransitions[i][j])).
func logSumExpTransition(previous []float64, logTransitions [][]float64, j int) float64 {
	largest := math.Inf(-1)
	for i := range previous {
		if value := previous[i] + logTransitions[i][j]; value > largest {
			largest = value
		}
	}
	if !isFinite(largest) {
		return largest
	}
	var total float64
	for i := range previous {
		total += math.Exp(previous[i] + logTransitions[i][j] - largest)
	}
	return largest + math.Log(total)
}

// logSumExp returns log(Σ exp(values)), or -Inf when every value is -Inf.
func logSumExp(values []float64) float64 {
	largest := math.Inf(-1)
	for _, value := range values {
		if value > largest {
			largest = value
		}
	}
	if !isFinite(largest) {
		return largest
	}
	var total float64
	for _, value := range values {
		total += math.Exp(value - largest)
	}
	return largest + math.Log(total)
}

// backwardLog is the backward recursion in log space.
func backwardLog(emissions [][]float64, logTransitions [][]float64) [][]float64 {
	n := len(emissions)
	states := len(logTransitions)
	beta := make([][]float64, n)
	last := make([]float64, states)
	for j := range last {
		last[j] = 0
	}
	beta[n-1] = last

	for t := n - 2; t >= 0; t-- {
		row := make([]float64, states)
		for i := 0; i < states; i++ {
			largest := math.Inf(-1)
			for j := 0; j < states; j++ {
				if value := logTransitions[i][j] + emissions[t+1][j] + beta[t+1][j]; value > largest {
					largest = value
				}
			}
			if !isFinite(largest) {
				row[i] = largest
				continue
			}
			var total float64
			for j := 0; j < states; j++ {
				total += math.Exp(logTransitions[i][j] + emissions[t+1][j] + beta[t+1][j] - largest)
			}
			row[i] = largest + math.Log(total)
		}
		beta[t] = row
	}
	return beta
}

// posteriors turns the log-space forward and backward tables into state
// responsibilities (gamma), expected occupancies and expected transition counts
// (xi), each normalised at every time step.
func posteriors(alpha, beta, logTransitions, emissions [][]float64, logLikelihood float64) (gamma [][]float64, occupancy []float64, xi [][]float64, ok bool) {
	n := len(alpha)
	states := len(alpha[0])
	gamma = make([][]float64, n)
	occupancy = make([]float64, states)
	xi = newMatrix(states, states)

	for t := 0; t < n; t++ {
		row := make([]float64, states)
		largest := math.Inf(-1)
		for j := 0; j < states; j++ {
			row[j] = alpha[t][j] + beta[t][j] - logLikelihood
			if row[j] > largest {
				largest = row[j]
			}
		}
		if !isFinite(largest) {
			return nil, nil, nil, false
		}
		var total float64
		for j := 0; j < states; j++ {
			row[j] = math.Exp(row[j] - largest)
			total += row[j]
		}
		if !(total > 0) || !isFinite(total) {
			return nil, nil, nil, false
		}
		for j := 0; j < states; j++ {
			row[j] /= total
			occupancy[j] += row[j]
		}
		gamma[t] = row
	}

	for t := 0; t+1 < n; t++ {
		block := newMatrix(states, states)
		var total float64
		for i := 0; i < states; i++ {
			for j := 0; j < states; j++ {
				block[i][j] = math.Exp(alpha[t][i] + logTransitions[i][j] + emissions[t+1][j] + beta[t+1][j] - logLikelihood)
				total += block[i][j]
			}
		}
		if !(total > 0) || !isFinite(total) {
			return nil, nil, nil, false
		}
		for i := 0; i < states; i++ {
			for j := 0; j < states; j++ {
				xi[i][j] += block[i][j] / total
			}
		}
	}

	return gamma, occupancy, xi, true
}

// hmmBIC is the selection criterion. Free parameters: states-1 initial
// probabilities, states·dimensions means, states·dimensions variances and
// states·(states-1) transitions.
func hmmBIC(logLikelihood float64, states, dimensions, observations int) float64 {
	free := float64((states - 1) + 2*states*dimensions + states*(states-1))
	return -2*logLikelihood + free*math.Log(float64(observations))
}

// checkObservations validates a rectangular, finite observation matrix and
// returns its width.
func checkObservations(observations [][]float64, name string) (int, error) {
	if len(observations) == 0 {
		return 0, fmt.Errorf("%w: %s are empty", ErrInvalidInput, name)
	}
	dimensions := len(observations[0])
	if dimensions < 1 {
		return 0, fmt.Errorf("%w: %s[0] has no dimensions", ErrInvalidInput, name)
	}
	for i, row := range observations {
		if len(row) != dimensions {
			return 0, fmt.Errorf("%w: %s[%d] has %d dimension(s), expected %d", ErrInvalidInput, name, i, len(row), dimensions)
		}
		for d, value := range row {
			if !isFinite(value) {
				return 0, fmt.Errorf("%w: %s[%d][%d] is not finite (%v)", ErrInvalidInput, name, i, d, value)
			}
		}
	}
	return dimensions, nil
}

// pooledMoments returns the per-dimension mean and Bessel-corrected variance
// of the historical window, and refuses a dimension without dispersion: a
// constant column identifies no state mean and no state variance.
func pooledMoments(window [][]float64, dimensions int) (mean, variance []float64, err error) {
	mean = make([]float64, dimensions)
	variance = make([]float64, dimensions)
	n := float64(len(window))
	for d := 0; d < dimensions; d++ {
		column := make([]float64, len(window))
		for i, row := range window {
			column[i] = row[d]
		}
		columnMean, columnStdDev := sampleMeanStdDev(column)
		if !(columnStdDev > 0) || !isFinite(columnStdDev) {
			return nil, nil, fmt.Errorf("%w: dimension %d has no dispersion across the historical window, its state means are not identifiable",
				ErrNotIdentified, d)
		}
		mean[d] = columnMean
		variance[d] = columnStdDev * columnStdDev * (n - 1) / n
	}
	return mean, variance, nil
}
